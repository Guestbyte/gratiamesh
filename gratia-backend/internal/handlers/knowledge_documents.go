package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"gratia/internal/dataproducts"
	"gratia/internal/audit"
	"gratia/internal/db"
	"gratia/internal/resourceacl"
	"gratia/internal/httpx"
	"gratia/internal/knowledgesvc"
	"gratia/internal/storage"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type knowledgeDocumentPreviewResponse struct {
	FileName    string `json:"filename"`
	ContentType string `json:"content_type,omitempty"`
	Text        string `json:"text,omitempty"`
	Note        string `json:"note,omitempty"`
	Truncated   bool   `json:"truncated,omitempty"`
}

func getKnowledgeDocument(ctx context.Context, queries *db.Queries, knowledgeID, docID uuid.UUID) (db.GratiaKnowledgeDocument, error) {
	doc, err := queries.GetKnowledgeDocumentByID(ctx, docID)
	if err != nil {
		return db.GratiaKnowledgeDocument{}, err
	}
	if doc.KnowledgeID != knowledgeID {
		return db.GratiaKnowledgeDocument{}, fmt.Errorf("not found")
	}
	return doc, nil
}

// UploadKnowledgeDocument adds a file to an existing knowledge collection.
func UploadKnowledgeDocument(w http.ResponseWriter, r *http.Request) {
	if !storage.Default().Enabled() {
		httpx.WriteError(w, http.StatusServiceUnavailable, "object storage not configured")
		return
	}
	knowledgeID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid knowledge id")
		return
	}
	if err := r.ParseMultipartForm(50 << 20); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid multipart")
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "file required")
		return
	}
	defer file.Close()

	ctx := r.Context()
	queries := db.New(db.Pool)
	k, err := queries.GetKnowledgeByID(ctx, knowledgeID)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if k.SourceType == "s3" {
		httpx.WriteError(w, http.StatusBadRequest, "use sync-s3 for s3-backed knowledge")
		return
	}
	if k.SourceType == "git" {
		httpx.WriteError(w, http.StatusBadRequest, "use sync-git for git-backed knowledge")
		return
	}
	if k.SourceType == "web" {
		httpx.WriteError(w, http.StatusBadRequest, "use sync-web for web-backed knowledge")
		return
	}

	raw, err := io.ReadAll(io.LimitReader(file, 50<<20))
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "read failed")
		return
	}
	contentType := header.Header.Get("Content-Type")
	if contentType == "" {
		contentType = "application/octet-stream"
	}

	docID := uuid.New()
	objectKey := storage.Key(storage.PrefixKnowledge, knowledgeID.String()+"/"+docID.String(), header.Filename)
	if err := storage.Default().Put(ctx, objectKey, contentType, raw); err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "storage upload failed")
		return
	}

	doc, err := queries.CreateKnowledgeDocument(ctx, db.CreateKnowledgeDocumentParams{
		KnowledgeID:   knowledgeID,
		FileName:      header.Filename,
		ContentType:   pgtype.Text{String: contentType, Valid: true},
		FileSize:      pgtype.Int8{Int64: int64(len(raw)), Valid: true},
		StorageKey:    pgtype.Text{String: objectKey, Valid: true},
		ExtractedText: pgtype.Text{},
		Status:        "pending",
		SourceURI:     pgtype.Text{},
	})
	if err != nil {
		_ = storage.Default().Delete(ctx, objectKey)
		httpx.WriteInternalError(w, "handlers/knowledge_documents", err)
		return
	}

	if err := knowledgesvc.EnqueueDocumentIngest(ctx, queries, doc.ID); err != nil {
		httpx.WriteInternalError(w, "handlers/knowledge_documents", fmt.Errorf("enqueue ingest: %w", err))
		return
	}

	doc, _ = queries.GetKnowledgeDocumentByID(ctx, doc.ID)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusAccepted)
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"document": doc,
		"queued":   true,
	})
}

func RetryKnowledgeDocument(w http.ResponseWriter, r *http.Request) {
	knowledgeID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid knowledge id")
		return
	}
	docID, err := uuid.Parse(chi.URLParam(r, "docId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid document id")
		return
	}
	ctx := r.Context()
	queries := db.New(db.Pool)
	if err := knowledgesvc.RetryDocumentIngest(ctx, queries, knowledgeID, docID); err != nil {
		if errors.Is(err, knowledgesvc.ErrDocumentNotFound) || errors.Is(err, pgx.ErrNoRows) {
			http.NotFound(w, r)
			return
		}
		if errors.Is(err, knowledgesvc.ErrIndexInProgress) {
			httpx.WriteError(w, http.StatusConflict, err.Error())
			return
		}
		httpx.WriteErrorFromErr(w, http.StatusBadRequest, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{"requeued": true})
}

func DeleteKnowledgeDocument(w http.ResponseWriter, r *http.Request) {
	knowledgeID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid knowledge id")
		return
	}
	docID, err := uuid.Parse(chi.URLParam(r, "docId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid document id")
		return
	}
	ctx := r.Context()
	queries := db.New(db.Pool)
	k, err := queries.GetKnowledgeByID(ctx, knowledgeID)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if k.SourceType == "s3" {
		httpx.WriteError(w, http.StatusBadRequest, "cannot delete documents from s3-backed knowledge; remove files from the bucket and sync")
		return
	}
	doc, err := queries.GetKnowledgeDocumentByID(ctx, docID)
	if err != nil || doc.KnowledgeID != knowledgeID {
		http.NotFound(w, r)
		return
	}
	storageKey, err := queries.DeleteKnowledgeDocument(ctx, docID)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/knowledge_documents", err)
		return
	}
	if storageKey.Valid && storageKey.String != "" {
		_ = storage.Default().Delete(ctx, storageKey.String)
	}
	// Soft-orphan DP records that pointed at this document (plan: source_missing).
	markRecordsSourceMissing(ctx, knowledgeID, docID)
	// Rebuild chunks/embeddings on the worker (same path as "Reindex all").
	// Document row is already gone; ignore ErrIndexInProgress (another job holds the lock).
	reindexQueued := true
	if err := knowledgesvc.EnqueueKnowledgeReindex(ctx, queries, knowledgeID, "document_delete"); err != nil {
		if !errors.Is(err, knowledgesvc.ErrIndexInProgress) {
			httpx.WriteInternalError(w, "handlers/knowledge_documents", err)
			return
		}
		reindexQueued = false
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusAccepted)
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"deleted":        true,
		"knowledge_id":   knowledgeID,
		"reindex_queued": reindexQueued,
		"job_kind":       "ReindexKnowledgeJob",
	})
}

func requireKnowledgeReadAccess(w http.ResponseWriter, r *http.Request, queries *db.Queries, knowledgeID uuid.UUID) (uuid.UUID, bool) {
	k, err := queries.GetKnowledgeByID(r.Context(), knowledgeID)
	if err != nil {
		http.NotFound(w, r)
		return uuid.Nil, false
	}
	var ownerID uuid.UUID
	if k.OwnerUserID.Valid {
		ownerID = k.OwnerUserID.UUID
	}
	if !writeIfRestricted(w, r, queries, resourceacl.TypeKnowledge, k.ID, ownerID) {
		return uuid.Nil, false
	}
	return ownerID, true
}

func loadDocAllowedGroups(ctx context.Context, docID uuid.UUID) ([]uuid.UUID, error) {
	var groups []uuid.UUID
	err := db.Pool.QueryRow(ctx, "SELECT COALESCE(allowed_groups, '{}') FROM gratia.knowledge_documents WHERE id = $1", docID).Scan(&groups)
	return groups, err
}

func DownloadKnowledgeDocument(w http.ResponseWriter, r *http.Request) {
	knowledgeID, docID, ok := parseKnowledgeDocumentIDs(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	queries := db.New(db.Pool)
	ownerID, allowed := requireKnowledgeReadAccess(w, r, queries, knowledgeID)
	if !allowed {
		return
	}
	doc, err := getKnowledgeDocument(ctx, queries, knowledgeID, docID)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if docGroups, derr := loadDocAllowedGroups(ctx, doc.ID); derr == nil && len(docGroups) > 0 {
		userGroups, bypass, serr := resourceacl.DocACLScope(ctx, queries, ownerID)
		if serr != nil || !resourceacl.DocAllowed(docGroups, userGroups, bypass) {
			http.NotFound(w, r)
			return
		}
	}
	raw, contentType, err := knowledgesvc.LoadDocumentBytes(ctx, doc)
	if err != nil {
		httpx.WriteErrorFromErr(w, http.StatusNotFound, err)
		return
	}
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	asciiName := strings.ToValidUTF8(doc.FileName, "_")
	if asciiName == "" {
		asciiName = "file"
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", fmt.Sprintf(
		`attachment; filename="%s"; filename*=UTF-8''%s`,
		asciiName,
		url.PathEscape(doc.FileName),
	))
	audit.Record(ctx, queries, audit.Event{
		Action:       "knowledge.document.download",
		ResourceType: "knowledge_document",
		ResourceID:   doc.ID.String(),
		Detail:       map[string]interface{}{"knowledge_id": knowledgeID.String()},
	})
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(raw)
}

func PreviewKnowledgeDocument(w http.ResponseWriter, r *http.Request) {
	knowledgeID, docID, ok := parseKnowledgeDocumentIDs(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	queries := db.New(db.Pool)
	ownerID, allowed := requireKnowledgeReadAccess(w, r, queries, knowledgeID)
	if !allowed {
		return
	}
	doc, err := getKnowledgeDocument(ctx, queries, knowledgeID, docID)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if docGroups, derr := loadDocAllowedGroups(ctx, doc.ID); derr == nil && len(docGroups) > 0 {
		userGroups, bypass, serr := resourceacl.DocACLScope(ctx, queries, ownerID)
		if serr != nil || !resourceacl.DocAllowed(docGroups, userGroups, bypass) {
			http.NotFound(w, r)
			return
		}
	}
	text, note, truncated, err := knowledgesvc.PreviewDocument(ctx, doc)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/knowledge_documents", err)
		return
	}
	ct := ""
	if doc.ContentType.Valid {
		ct = doc.ContentType.String
	}
	audit.Record(ctx, queries, audit.Event{
		Action:       "knowledge.document.preview",
		ResourceType: "knowledge_document",
		ResourceID:   doc.ID.String(),
		Detail:       map[string]interface{}{"knowledge_id": knowledgeID.String()},
	})
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(knowledgeDocumentPreviewResponse{
		FileName:    doc.FileName,
		ContentType: ct,
		Text:        text,
		Note:        note,
		Truncated:   truncated,
	})
}

func parseKnowledgeDocumentIDs(w http.ResponseWriter, r *http.Request) (uuid.UUID, uuid.UUID, bool) {
	knowledgeID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid knowledge id")
		return uuid.Nil, uuid.Nil, false
	}
	docID, err := uuid.Parse(chi.URLParam(r, "docId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid document id")
		return uuid.Nil, uuid.Nil, false
	}
	return knowledgeID, docID, true
}

func ListKnowledgeDocuments(w http.ResponseWriter, r *http.Request) {
	knowledgeID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	ctx := r.Context()
	queries := db.New(db.Pool)
	ownerID, allowed := requireKnowledgeReadAccess(w, r, queries, knowledgeID)
	if !allowed {
		return
	}
	docs, err := knowledgesvc.EnrichedKnowledgeDocuments(ctx, queries, knowledgeID)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/knowledge_documents", err)
		return
	}
	docGroupsMap := map[string][]uuid.UUID{}
	if rows, qerr := db.Pool.Query(ctx, "SELECT id, COALESCE(allowed_groups, '{}') FROM gratia.knowledge_documents WHERE knowledge_id = $1", knowledgeID); qerr == nil {
		defer rows.Close()
		for rows.Next() {
			var did uuid.UUID
			var gs []uuid.UUID
			if rows.Scan(&did, &gs) == nil {
				docGroupsMap[did.String()] = gs
			}
		}
	}
	userGroups, bypass, err := resourceacl.DocACLScope(ctx, queries, ownerID)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/knowledge_documents", err)
		return
	}
	filtered := make([]map[string]interface{}, 0, len(docs))
	for _, m := range docs {
		idStr, _ := m["id"].(string)
		ag := docGroupsMap[idStr]
		if !resourceacl.DocAllowed(ag, userGroups, bypass) {
			continue
		}
		agStrs := make([]string, 0, len(ag))
		for _, g := range ag {
			agStrs = append(agStrs, g.String())
		}
		m["allowed_groups"] = agStrs
		filtered = append(filtered, m)
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(filtered)
}

// PutKnowledgeDocumentACL PUT /api/v1/knowledge/{id}/documents/{docId}/acl
func PutKnowledgeDocumentACL(w http.ResponseWriter, r *http.Request) {
	knowledgeID, docID, ok := parseKnowledgeDocumentIDs(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	queries := db.New(db.Pool)
	if _, allowed := requireKnowledgeReadAccess(w, r, queries, knowledgeID); !allowed {
		return
	}
	if _, err := getKnowledgeDocument(ctx, queries, knowledgeID, docID); err != nil {
		http.NotFound(w, r)
		return
	}
	var req struct {
		AllowedGroups []string `json:"allowed_groups"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid json")
		return
	}
	groups := make([]uuid.UUID, 0, len(req.AllowedGroups))
	seen := map[uuid.UUID]bool{}
	for _, raw := range req.AllowedGroups {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}
		gid, gerr := dataproducts.ResolveGroupRef(ctx, queries, raw, raw)
		if gerr != nil {
			httpx.WriteError(w, http.StatusBadRequest, gerr.Error())
			return
		}
		if !seen[gid] {
			seen[gid] = true
			groups = append(groups, gid)
		}
	}
	if _, err := db.Pool.Exec(ctx, "UPDATE gratia.knowledge_documents SET allowed_groups = $1, updated_at = now() WHERE id = $2 AND knowledge_id = $3", groups, docID, knowledgeID); err != nil {
		httpx.WriteInternalError(w, "handlers/knowledge-doc-acl", err)
		return
	}
	audit.Record(ctx, queries, audit.Event{
		Action: "knowledge.document.acl.update", ResourceType: "knowledge_document",
		ResourceID: docID.String(), Summary: "updated document allowed_groups",
		Detail: map[string]any{"knowledge_id": knowledgeID.String(), "count": len(groups)},
	})
	out := make([]string, 0, len(groups))
	for _, g := range groups {
		out = append(out, g.String())
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"knowledge_id":   knowledgeID.String(),
		"document_id":    docID.String(),
		"allowed_groups": out,
	})
}

func markRecordsSourceMissing(ctx context.Context, knowledgeID, docID uuid.UUID) {
	q := db.New(db.Pool)
	links, err := q.ListKnowledgeDataProductLinks(ctx, knowledgeID)
	if err != nil {
		return
	}
	for _, link := range links {
		dp, err := q.GetDataProductByID(ctx, link.DataProductID)
		if err != nil || !dp.RecordsRelation.Valid {
			continue
		}
		store, err := recordStoreFor(dp)
		if err != nil {
			continue
		}
		_, _ = store.MarkSourceMissing(ctx, docID)
	}
}

// silence unused import guard if recordStoreFor moves
var _ = dataproducts.MaxUserFields
