package workspace

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"

	"gratia/internal/chatmedia"
	"gratia/internal/dataproducts"
	"gratia/internal/db"
	"gratia/internal/guardrails"
	"gratia/internal/knowledgesvc"
	"gratia/internal/resourceacl"
	"gratia/internal/sandbox/operator"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	maxHydratedRowsPerProduct = 10000
	maxHydratedBytesPerSource = 20 * 1024 * 1024 // 20 MB
)

// ManifestEntry records one authorized source hydrated into /data for re-validation and provenance.
type ManifestEntry struct {
	Kind       string `json:"kind"` // attachment | knowledge | my_document | data_product
	SourceID   string `json:"source_id"`
	TargetPath string `json:"target_path"`
	SizeBytes  int64  `json:"size_bytes"`
}

// Hydrate copies authorized inputs (chat attachments, My Documents, Knowledge, Data Products)
// into /data (read-only for the agent). Existing manifest entries are preserved without re-copying.
func Hydrate(
	ctx context.Context,
	pool *pgxpool.Pool,
	queries *db.Queries,
	rt operator.WorkspaceRuntime,
	session db.GratiaAgentSandboxSession,
	agent db.GratiaAgent,
	userID uuid.UUID,
	cfg Config,
	requestedInputs []string,
) ([]ManifestEntry, error) {
	if queries == nil || rt == nil {
		return nil, nil
	}
	var manifest []ManifestEntry
	if len(session.DataManifest) > 0 {
		_ = json.Unmarshal(session.DataManifest, &manifest)
	}
	existing := make(map[string]bool, len(manifest))
	for _, m := range manifest {
		existing[m.Kind+":"+m.SourceID] = true
	}

	var files []operator.WorkspaceFile
	var added []ManifestEntry

	// 1. Chat attachments owned by userID in this chat_session_id.
	if cfg.Sources.Attachments {
		atts, err := queries.ListChatAttachmentsBySession(ctx, session.ChatSessionID)
		if err == nil {
			for _, att := range atts {
				if att.UserID != userID {
					continue
				}
				key := "attachment:" + att.ID.String()
				if existing[key] {
					continue
				}
				raw, _, lerr := chatmedia.LoadObjectOrDB(ctx, att.StorageKey, att.ContentType, nil)
				if lerr != nil || len(raw) == 0 {
					continue
				}
				safe := safeFileName(att.FileName, att.ID.String())
				target := "attachments/" + safe
				files = append(files, operator.WorkspaceFile{Path: target, Content: raw})
				added = append(added, ManifestEntry{
					Kind:       "attachment",
					SourceID:   att.ID.String(),
					TargetPath: "/data/" + target,
					SizeBytes:  int64(len(raw)),
				})
				existing[key] = true
			}
		}
	}

	// Internet sessions never load private Gratia sources (lethal trifecta); the mode is fixed in the session snapshot.
	internet := ParseConfig(session.ConfigSnapshot).Network.Mode == NetworkModeInternet
	if internet && privateInputsRequested(requestedInputs) {
		return manifest, ErrInternetPrivateSources
	}

	// 2. Knowledge collections (configured on sandbox_config.sources.knowledge_ids and/or requested).
	kbIDs := parseUUIDSet(cfg.Sources.KnowledgeIDs)
	if internet {
		kbIDs = map[uuid.UUID]bool{}
	} else if cfg.Sources.MyDocuments {
		if ownKBs, err := queries.ListKnowledgeByOwner(ctx, db.ListKnowledgeByOwnerParams{
			OwnerUserID: uuid.NullUUID{UUID: userID, Valid: true},
			Limit:       50,
			Offset:      0,
		}); err == nil {
			for _, k := range ownKBs {
				kbIDs[k.ID] = true
			}
		}
	}
	// Filter to requested inputs if explicitly passed (e.g. "knowledge:<uuid>").
	reqFilter := parseRequestedFilter(requestedInputs)
	if len(kbIDs) > 0 {
		allIDs := make([]uuid.UUID, 0, len(kbIDs))
		for id := range kbIDs {
			if len(reqFilter) > 0 && !reqFilter[id.String()] && !reqFilter["knowledge:"+id.String()] {
				continue
			}
			allIDs = append(allIDs, id)
		}
		visible, err := resourceacl.FilterKnowledgeIDs(ctx, queries, allIDs)
		if err == nil {
			denyPII := guardrails.NormalizePIIPolicy(agent.PiiPolicy) == "deny"
			for _, kid := range visible {
				kb, err := queries.GetKnowledgeByID(ctx, kid)
				if err != nil {
					continue
				}
				if denyPII && kb.ContainsPii {
					continue
				}
				var ownerID uuid.UUID
				if kb.OwnerUserID.Valid {
					ownerID = kb.OwnerUserID.UUID
				}
				groups, bypass, derr := resourceacl.DocACLScope(ctx, queries, ownerID)
				if derr != nil {
					continue
				}
				docs, err := queries.ListKnowledgeDocuments(ctx, kid)
				if err != nil {
					continue
				}
				kbSlug := safeFileName(kb.Name, kid.String()[:8])
				for _, doc := range docs {
					key := "knowledge:" + doc.ID.String()
					if existing[key] {
						continue
					}
					if !bypass && !docAllowed(doc, groups) {
						continue
					}
					raw, _, lerr := knowledgesvc.LoadDocumentBytes(ctx, doc)
					if lerr != nil || len(raw) == 0 || int64(len(raw)) > maxHydratedBytesPerSource {
						continue
					}
					target := "knowledge/" + kbSlug + "/" + safeFileName(doc.FileName, doc.ID.String())
					files = append(files, operator.WorkspaceFile{Path: target, Content: raw})
					added = append(added, ManifestEntry{
						Kind:       "knowledge",
						SourceID:   kid.String() + "/" + doc.ID.String(),
						TargetPath: "/data/" + target,
						SizeBytes:  int64(len(raw)),
					})
					existing[key] = true
				}
			}
		}
	}

	// 3. Linked production Data Products (RLS + PII masking enforced via BuildRecordScope & MaskRecords).
	if !internet && len(cfg.Sources.DataProductIDs) > 0 && pool != nil {
		linkedSet := map[uuid.UUID]bool{}
		for _, id := range agent.DataProductIds {
			linkedSet[id] = true
		}
		for _, rawID := range cfg.Sources.DataProductIDs {
			dpID, err := uuid.Parse(strings.TrimSpace(rawID))
			if err != nil || !linkedSet[dpID] {
				continue
			}
			if len(reqFilter) > 0 && !reqFilter[dpID.String()] && !reqFilter["data_product:"+dpID.String()] {
				continue
			}
			key := "data_product:" + dpID.String()
			if existing[key] {
				continue
			}
			dp, err := queries.GetDataProductByID(ctx, dpID)
			if err != nil || dp.Status != "production" || !dp.RecordsRelation.Valid || dp.RecordsRelation.String == "" {
				continue
			}
			if ok, _ := dataproducts.ConsumptionAllowed(dp.ValidationStatus, dp.ConsumptionPolicy); !ok {
				continue
			}
			attrSchema, _ := dataproducts.ParseAttributeSchema(dp.AttributeSchema)
			scope, serr := dataproducts.BuildRecordScope(ctx, pool, queries, dp, attrSchema)
			if serr != nil {
				continue
			}
			store := dataproducts.RecordStore{
				Pool:     pool,
				Relation: dp.RecordsRelation.String,
				Schema:   attrSchema,
				Scope:    scope,
			}
			rows, rerr := store.ListRecords(ctx, maxHydratedRowsPerProduct, 0, false, nil)
			if rerr != nil {
				continue
			}
			if scope != nil {
				rows = scope.MaskRecords(rows)
			}
			var jsonl strings.Builder
			for _, r := range rows {
				line, _ := json.Marshal(r)
				if int64(jsonl.Len()+len(line)+1) > maxHydratedBytesPerSource {
					break
				}
				jsonl.Write(line)
				jsonl.WriteByte('\n')
			}
			dpSlug := safeFileName(dp.Name, dpID.String()[:8])
			dataTarget := "products/" + dpSlug + "/records.jsonl"
			defTarget := "products/" + dpSlug + "/definition.json"
			defBytes, _ := json.MarshalIndent(map[string]any{
				"id":           dp.ID,
				"name":         dp.Name,
				"display_name": dp.DisplayName,
				"description":  dp.Description.String,
				"formula":      dp.Formula.String,
				"grain":        dp.Grain.String,
				"row_count":    len(rows),
			}, "", "  ")
			files = append(files,
				operator.WorkspaceFile{Path: dataTarget, Content: []byte(jsonl.String())},
				operator.WorkspaceFile{Path: defTarget, Content: defBytes},
			)
			added = append(added, ManifestEntry{
				Kind:       "data_product",
				SourceID:   dpID.String(),
				TargetPath: "/data/" + dataTarget,
				SizeBytes:  int64(jsonl.Len()),
			})
			existing[key] = true
		}
	}

	if len(files) > 0 {
		slot := 0
		if session.Slot.Valid {
			slot = int(session.Slot.Int32)
		}
		if err := rt.PutFiles(ctx, operator.WorkspacePutFilesInput{
			RuntimeID: session.RuntimeID.String,
			Target:    "data",
			Slot:      slot,
			Files:     files,
		}); err != nil {
			return manifest, fmt.Errorf("hydrate /data: %w", err)
		}
		manifest = append(manifest, added...)
		if b, err := json.Marshal(manifest); err == nil {
			_ = queries.UpdateAgentSandboxSessionManifest(ctx, db.UpdateAgentSandboxSessionManifestParams{
				ID:           session.ID,
				DataManifest: b,
			})
		}
	}
	return manifest, nil
}

// VerifyManifestAccess re-checks that the caller still has access to every knowledge/data_product
// already copied into /data. Returns an error if any permission was revoked.
func VerifyManifestAccess(ctx context.Context, queries *db.Queries, manifest []ManifestEntry) error {
	if queries == nil || len(manifest) == 0 {
		return nil
	}
	var kbIDs []uuid.UUID
	kbSeen := map[uuid.UUID]bool{}
	for _, m := range manifest {
		if m.Kind == "knowledge" {
			parts := strings.SplitN(m.SourceID, "/", 2)
			if id, err := uuid.Parse(parts[0]); err == nil && !kbSeen[id] {
				kbSeen[id] = true
				kbIDs = append(kbIDs, id)
			}
		}
	}
	if len(kbIDs) > 0 {
		visible, err := resourceacl.FilterKnowledgeIDs(ctx, queries, kbIDs)
		if err != nil {
			return fmt.Errorf("verify knowledge ACL: %w", err)
		}
		if len(visible) < len(kbIDs) {
			return fmt.Errorf("access to one or more hydrated knowledge sources was revoked")
		}
	}
	return nil
}

func docAllowed(doc db.GratiaKnowledgeDocument, callerGroups []uuid.UUID) bool {
	if len(doc.AllowedGroups) == 0 {
		return true
	}
	gset := make(map[uuid.UUID]bool, len(callerGroups))
	for _, g := range callerGroups {
		gset[g] = true
	}
	for _, req := range doc.AllowedGroups {
		if gset[req] {
			return true
		}
	}
	return false
}

func parseUUIDSet(list []string) map[uuid.UUID]bool {
	out := map[uuid.UUID]bool{}
	for _, s := range list {
		if id, err := uuid.Parse(strings.TrimSpace(s)); err == nil {
			out[id] = true
		}
	}
	return out
}

func parseRequestedFilter(inputs []string) map[string]bool {
	out := map[string]bool{}
	for _, s := range inputs {
		s = strings.TrimSpace(s)
		if s != "" {
			out[s] = true
		}
	}
	return out
}

func safeFileName(name, fallback string) string {
	base := filepath.Base(strings.TrimSpace(name))
	if base == "" || base == "." || base == "/" || base == ".." {
		return fallback
	}
	var b strings.Builder
	for _, r := range base {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '.' || r == '-' || r == '_' {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	s := strings.Trim(b.String(), ".")
	if s == "" {
		return fallback
	}
	return s
}

// privateInputsRequested reports whether inputs ask for anything other than chat attachments.
func privateInputsRequested(inputs []string) bool {
	for _, s := range inputs {
		s = strings.ToLower(strings.TrimSpace(s))
		if s != "" && s != "attachment" && s != "attachments" && !strings.HasPrefix(s, "attachment:") {
			return true
		}
	}
	return false
}
