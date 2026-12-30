package handlers

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"gratia/internal/audit"
	"gratia/internal/auth"
	"gratia/internal/db"
	"gratia/internal/httpx"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

type userDataExportPayload struct {
	ExportedAt          string                 `json:"exported_at"`
	FormatVersion       string                 `json:"format_version"`
	AIGeneratedNotice   string                 `json:"ai_generated_notice"`
	User                exportedUserProfile    `json:"user"`
	ChatSessions        []exportedChatSession  `json:"chat_sessions"`
	ChatMessages        []exportedChatMessage  `json:"chat_messages"`
	Feedback            []exportedFeedbackItem `json:"feedback"`
	MyDocuments         []exportedMyDocument   `json:"my_documents,omitempty"`
	MyDocumentsExcluded bool                   `json:"my_documents_excluded,omitempty"`
}

type exportedUserProfile struct {
	ID        string `json:"id"`
	Email     string `json:"email"`
	Name      string `json:"name"`
	Role      string `json:"role"`
	Enabled   bool   `json:"enabled"`
	CreatedAt string `json:"created_at"`
}

type exportedChatSession struct {
	ID           string `json:"id"`
	AgentID      string `json:"agent_id"`
	Title        string `json:"title,omitempty"`
	MessageCount int32  `json:"message_count"`
	CreatedAt    string `json:"created_at"`
	LastActiveAt string `json:"last_active_at"`
}

type exportedChatMessage struct {
	ID          string `json:"id"`
	SessionID   string `json:"session_id"`
	Ord         int32  `json:"ord"`
	Role        string `json:"role"`
	AIGenerated bool   `json:"ai_generated"`
	Content     string `json:"content"`
	CreatedAt   string `json:"created_at"`
}

type exportedFeedbackItem struct {
	ID          string `json:"id"`
	MessageID   string `json:"message_id,omitempty"`
	RunID       string `json:"run_id,omitempty"`
	KnowledgeID string `json:"knowledge_id,omitempty"`
	Rating      int32  `json:"rating"`
	Comment     string `json:"comment,omitempty"`
	CreatedAt   string `json:"created_at"`
}

type exportedMyDocument struct {
	CollectionID   string `json:"collection_id"`
	CollectionName string `json:"collection_name"`
	DocumentID     string `json:"document_id"`
	Filename       string `json:"filename"`
	ContentType    string `json:"content_type,omitempty"`
	SizeBytes      int64  `json:"size_bytes"`
	Status         string `json:"status,omitempty"`
	CreatedAt      string `json:"created_at"`
}

// ExportMyData GET /api/v1/users/me/data-export?format=json|csv
// Self-service GDPR portability export for the authenticated user (includes own My Documents metadata).
func ExportMyData(w http.ResponseWriter, r *http.Request) {
	uidStr, err := auth.CurrentUserID(r.Context())
	if err != nil {
		httpx.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	uid, err := uuid.Parse(uidStr)
	if err != nil {
		httpx.WriteError(w, http.StatusUnauthorized, "invalid user id")
		return
	}
	serveUserDataExport(w, r, uid, uid)
}

// ExportUserData GET /api/v1/users/{id}/data-export?format=json|csv
// Admin GDPR portability export for a target user. My Documents (knowledge_personal)
// is strictly excluded whenever actorUserID != targetUserID.
func ExportUserData(w http.ResponseWriter, r *http.Request) {
	actorStr, err := auth.CurrentUserID(r.Context())
	if err != nil {
		httpx.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	actorID, err := uuid.Parse(actorStr)
	if err != nil {
		httpx.WriteError(w, http.StatusUnauthorized, "invalid actor id")
		return
	}
	targetID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid user id")
		return
	}
	serveUserDataExport(w, r, actorID, targetID)
}

func serveUserDataExport(w http.ResponseWriter, r *http.Request, actorID, targetID uuid.UUID) {
	format := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("format")))
	if format == "" {
		format = "json"
	}
	if format != "json" && format != "csv" {
		httpx.WriteError(w, http.StatusBadRequest, "format must be json or csv")
		return
	}

	ctx := r.Context()
	queries := db.New(db.Pool)
	user, err := queries.GetUserByID(ctx, targetID)
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "user not found")
		return
	}

	isOwner := actorID == targetID
	payload, err := buildUserDataExport(ctx, user, isOwner)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/user_data_export", err)
		return
	}

	audit.Record(ctx, queries, audit.Event{
		Action:       "user.data_export",
		ResourceType: "user",
		ResourceID:   targetID.String(),
		ResourceName: user.Email,
		Detail: map[string]interface{}{
			"format":                format,
			"self_service":          isOwner,
			"sessions":              len(payload.ChatSessions),
			"messages":              len(payload.ChatMessages),
			"feedback":              len(payload.Feedback),
			"my_documents_included": isOwner,
		},
	})

	stamp := time.Now().UTC().Format("20060102-150405")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Gratia-AI-Generated", "partial")

	if format == "csv" {
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=\"gratia-user-export-%s.csv\"", stamp))
		writeUserDataExportCSV(w, payload)
		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=\"gratia-user-export-%s.json\"", stamp))
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	_ = enc.Encode(payload)
}

func buildUserDataExport(ctx context.Context, user db.GratiaUser, includeMyDocs bool) (userDataExportPayload, error) {
	out := userDataExportPayload{
		ExportedAt:        time.Now().UTC().Format(time.RFC3339),
		FormatVersion:     "1.0",
		AIGeneratedNotice: "Assistant responses in this export were generated by AI.",
		User: exportedUserProfile{
			ID:        user.ID.String(),
			Email:     user.Email,
			Name:      user.Name,
			Role:      user.Role,
			Enabled:   user.Enabled,
			CreatedAt: formatTS(user.CreatedAt),
		},
		ChatSessions:        []exportedChatSession{},
		ChatMessages:        []exportedChatMessage{},
		Feedback:            []exportedFeedbackItem{},
		MyDocumentsExcluded: !includeMyDocs,
	}

	// 1. Chat sessions
	sRows, err := db.Pool.Query(ctx, `
		SELECT id, agent_id, COALESCE(title, ''), message_count, created_at, last_active_at
		FROM gratia.chat_sessions
		WHERE user_id = $1
		ORDER BY created_at ASC`, user.ID)
	if err != nil {
		return out, err
	}
	for sRows.Next() {
		var s exportedChatSession
		var id, agentID uuid.UUID
		var createdAt, lastActive pgtype.Timestamptz
		if err := sRows.Scan(&id, &agentID, &s.Title, &s.MessageCount, &createdAt, &lastActive); err != nil {
			sRows.Close()
			return out, err
		}
		s.ID = id.String()
		s.AgentID = agentID.String()
		s.CreatedAt = formatTS(createdAt)
		s.LastActiveAt = formatTS(lastActive)
		out.ChatSessions = append(out.ChatSessions, s)
	}
	sRows.Close()
	if err := sRows.Err(); err != nil {
		return out, err
	}

	// 2. Chat messages for those sessions
	mRows, err := db.Pool.Query(ctx, `
		SELECT m.id, m.session_id, m.ord, m.role, m.content, m.created_at
		FROM gratia.chat_messages m
		JOIN gratia.chat_sessions s ON s.id = m.session_id
		WHERE s.user_id = $1
		ORDER BY m.created_at ASC, m.ord ASC`, user.ID)
	if err != nil {
		return out, err
	}
	for mRows.Next() {
		var m exportedChatMessage
		var id, sessID uuid.UUID
		var createdAt pgtype.Timestamptz
		if err := mRows.Scan(&id, &sessID, &m.Ord, &m.Role, &m.Content, &createdAt); err != nil {
			mRows.Close()
			return out, err
		}
		m.ID = id.String()
		m.SessionID = sessID.String()
		m.AIGenerated = m.Role == "assistant"
		m.CreatedAt = formatTS(createdAt)
		out.ChatMessages = append(out.ChatMessages, m)
	}
	mRows.Close()
	if err := mRows.Err(); err != nil {
		return out, err
	}

	// 3. Feedback
	fRows, err := db.Pool.Query(ctx, `
		SELECT id, message_id, run_id, knowledge_id, rating, COALESCE(comment, ''), created_at
		FROM gratia.feedback
		WHERE user_id = $1
		ORDER BY created_at ASC`, user.ID)
	if err != nil {
		return out, err
	}
	for fRows.Next() {
		var f exportedFeedbackItem
		var id uuid.UUID
		var msgID, runID, knowID uuid.NullUUID
		var createdAt pgtype.Timestamptz
		if err := fRows.Scan(&id, &msgID, &runID, &knowID, &f.Rating, &f.Comment, &createdAt); err != nil {
			fRows.Close()
			return out, err
		}
		f.ID = id.String()
		if msgID.Valid {
			f.MessageID = msgID.UUID.String()
		}
		if runID.Valid {
			f.RunID = runID.UUID.String()
		}
		if knowID.Valid {
			f.KnowledgeID = knowID.UUID.String()
		}
		f.CreatedAt = formatTS(createdAt)
		out.Feedback = append(out.Feedback, f)
	}
	fRows.Close()
	if err := fRows.Err(); err != nil {
		return out, err
	}

	// 4. My Documents metadata — strictly owner-only (never exposed to admin/root for another user).
	if includeMyDocs {
		out.MyDocuments = []exportedMyDocument{}
		dRows, err := db.Pool.Query(ctx, `
			SELECT k.id, k.name, d.id, d.file_name, COALESCE(d.content_type, ''), COALESCE(d.file_size, 0), COALESCE(d.status, ''), d.created_at
			FROM gratia.knowledge_personal kp
			JOIN gratia.knowledge k ON k.id = kp.knowledge_id
			JOIN gratia.knowledge_documents d ON d.knowledge_id = k.id
			WHERE k.owner_user_id = $1
			ORDER BY d.created_at ASC`, user.ID)
		if err != nil {
			return out, err
		}
		for dRows.Next() {
			var doc exportedMyDocument
			var colID, docID uuid.UUID
			var createdAt pgtype.Timestamptz
			if err := dRows.Scan(&colID, &doc.CollectionName, &docID, &doc.Filename, &doc.ContentType, &doc.SizeBytes, &doc.Status, &createdAt); err != nil {
				dRows.Close()
				return out, err
			}
			doc.CollectionID = colID.String()
			doc.DocumentID = docID.String()
			doc.CreatedAt = formatTS(createdAt)
			out.MyDocuments = append(out.MyDocuments, doc)
		}
		dRows.Close()
		if err := dRows.Err(); err != nil {
			return out, err
		}
	}

	return out, nil
}

func writeUserDataExportCSV(w http.ResponseWriter, p userDataExportPayload) {
	cw := csv.NewWriter(w)
	_ = cw.Write([]string{"record_type", "id", "parent_id", "created_at", "role_or_kind", "ai_generated", "title_or_name", "content_or_detail"})
	_ = cw.Write([]string{"profile", p.User.ID, "", p.User.CreatedAt, p.User.Role, "false", p.User.Name, p.User.Email})
	for _, s := range p.ChatSessions {
		_ = cw.Write([]string{"chat_session", s.ID, s.AgentID, s.CreatedAt, "session", "false", s.Title, "messages=" + strconv.Itoa(int(s.MessageCount))})
	}
	for _, m := range p.ChatMessages {
		_ = cw.Write([]string{"chat_message", m.ID, m.SessionID, m.CreatedAt, m.Role, strconv.FormatBool(m.AIGenerated), strconv.Itoa(int(m.Ord)), m.Content})
	}
	for _, f := range p.Feedback {
		parent := f.MessageID
		if parent == "" {
			parent = f.RunID
		}
		_ = cw.Write([]string{"feedback", f.ID, parent, f.CreatedAt, strconv.Itoa(int(f.Rating)), "false", "", f.Comment})
	}
	for _, d := range p.MyDocuments {
		_ = cw.Write([]string{"my_document", d.DocumentID, d.CollectionID, d.CreatedAt, d.ContentType, "false", d.Filename, fmt.Sprintf("collection=%s size=%d status=%s", d.CollectionName, d.SizeBytes, d.Status)})
	}
	cw.Flush()
}

func formatTS(ts pgtype.Timestamptz) string {
	if !ts.Valid {
		return ""
	}
	return ts.Time.UTC().Format(time.RFC3339)
}
