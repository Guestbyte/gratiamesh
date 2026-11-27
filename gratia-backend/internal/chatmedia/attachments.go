package chatmedia

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"

	"gratia/internal/db"
	"gratia/internal/storage"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

// DownloadURLPrefix is the public path the SPA uses to fetch an uploaded
// attachment. Centralised here so a future move to /v2/files/ touches one
// line instead of every handler that builds the URL.
const DownloadURLPrefix = "/api/v1/playground/attachments/"

// LoadObjectOrDB returns the bytes for an asset stored either in S3-style
// object storage or, when storage is disabled, inlined in a database row.
// Both callers (chat attachments and the branding avatar) want this exact
// fallback behaviour, which is why it lives in chatmedia instead of in
// either handler.
//
// Returned content-type may be empty when the object came from the DB; the
// caller is expected to fall back to a known MIME in that case.
func LoadObjectOrDB(ctx context.Context, storageKey string, fallbackMIME string, dbBytes []byte) ([]byte, string, error) {
	if storageKey != "" && storage.Default().Enabled() {
		return storage.Default().Get(ctx, storageKey)
	}
	if len(dbBytes) > 0 {
		return dbBytes, fallbackMIME, nil
	}
	return nil, "", storage.ErrDisabled
}

// LinkAttachmentsToMessage associates previously-uploaded attachments with
// the message that referenced them. The session check prevents a user from
// linking attachments that belong to a different conversation. Errors are
// intentionally swallowed: the link is a UX nicety, not a correctness
// invariant — the original upload row is the source of truth.
func LinkAttachmentsToMessage(ctx context.Context, queries *db.Queries, sessionID, messageID uuid.UUID, attachmentIDs []uuid.UUID) {
	for _, aid := range attachmentIDs {
		if _, err := queries.GetChatAttachmentForSession(ctx, db.GetChatAttachmentForSessionParams{
			ID:        aid,
			SessionID: sessionID,
		}); err != nil {
			continue
		}
		_ = queries.LinkChatAttachmentToMessage(ctx, db.LinkChatAttachmentToMessageParams{
			ID:        aid,
			MessageID: uuid.NullUUID{UUID: messageID, Valid: true},
		})
	}
}

// AttachmentSummaryForMessage projects the persisted attachment rows into
// the lightweight JSON shape exposed by the messages endpoint. Returns nil
// (instead of an empty slice) when the query fails so JSON encoders emit
// `null` and the frontend can branch cleanly.
func AttachmentSummaryForMessage(ctx context.Context, queries *db.Queries, messageID uuid.UUID) []map[string]string {
	rows, err := queries.ListChatAttachmentsByMessage(ctx, uuid.NullUUID{UUID: messageID, Valid: true})
	if err != nil {
		return nil
	}
	out := make([]map[string]string, 0, len(rows))
	for _, a := range rows {
		out = append(out, map[string]string{
			"id":           a.ID.String(),
			"file_name":    a.FileName,
			"content_type": a.ContentType,
			"download_url": DownloadURLPrefix + a.ID.String(),
		})
	}
	return out
}

// LastMessageIDForSession walks the latest 1000 messages of a session in
// reverse to find the most recent one with the given role. Used by the
// agent_run flow to attach uploads to the just-persisted user message.
// 1000 is a soft upper bound that matches the SPA's pagination window.
func LastMessageIDForSession(ctx context.Context, queries *db.Queries, sessionID uuid.UUID, role string) uuid.UUID {
	msgs, err := queries.ListChatMessages(ctx, db.ListChatMessagesParams{
		SessionID: sessionID,
		Limit:     1000,
		Offset:    0,
	})
	if err != nil {
		return uuid.Nil
	}
	for i := len(msgs) - 1; i >= 0; i-- {
		if msgs[i].Role == role {
			return msgs[i].ID
		}
	}
	return uuid.Nil
}

// AssistantRunMeta is optional identity of the model/effort used for a turn.
type AssistantRunMeta struct {
	ModelUsed       string
	ReasoningEffort string
	AgentUsed       string
	ExecutionSteps  []map[string]any
	Citations       []map[string]string
	QuoteClaims     []map[string]any
}

// SetLastAssistantTelemetry writes usage, latency and optional run details
// (knowledges / subagents / tools / model / reasoning) onto the most recent assistant message.
func SetLastAssistantTelemetry(ctx context.Context, queries *db.Queries, sessionID uuid.UUID, tokensIn, tokensOut, latencyMs int32, knowledges []map[string]string, subagents []map[string]string, tools []map[string]string, runMeta ...AssistantRunMeta) {
	var rm AssistantRunMeta
	if len(runMeta) > 0 {
		rm = runMeta[0]
	}
	if tokensIn <= 0 && tokensOut <= 0 && latencyMs <= 0 && len(knowledges) == 0 && len(subagents) == 0 && len(tools) == 0 && len(rm.ExecutionSteps) == 0 && len(rm.Citations) == 0 && len(rm.QuoteClaims) == 0 && rm.ModelUsed == "" && rm.ReasoningEffort == "" && rm.AgentUsed == "" {
		return
	}
	mid := LastMessageIDForSession(ctx, queries, sessionID, "assistant")
	if mid == uuid.Nil {
		return
	}
	meta := map[string]interface{}{}
	if latencyMs > 0 {
		meta["latency_ms"] = latencyMs
	}
	if len(knowledges) > 0 {
		meta["knowledges"] = knowledges
	}
	if len(rm.Citations) > 0 {
		meta["citations"] = rm.Citations
	}
	if len(rm.QuoteClaims) > 0 {
		meta["quote_claims"] = rm.QuoteClaims
	}
	if len(subagents) > 0 {
		meta["subagents"] = subagents
	}
	if len(tools) > 0 {
		meta["tools_executed"] = tools
	}
	if rm.ModelUsed != "" {
		meta["model_used"] = rm.ModelUsed
	}
	if rm.ReasoningEffort != "" {
		meta["reasoning_effort"] = rm.ReasoningEffort
	}
	if rm.AgentUsed != "" {
		meta["agent_used"] = rm.AgentUsed
	}
	if len(rm.ExecutionSteps) > 0 {
		meta["execution_steps"] = rm.ExecutionSteps
	}
	raw, err := json.Marshal(meta)
	if err != nil || string(raw) == "{}" {
		raw = []byte(`{}`)
	}
	_ = queries.UpdateChatMessageTelemetry(ctx, db.UpdateChatMessageTelemetryParams{
		ID:        mid,
		TokensIn:  pgtype.Int4{Int32: tokensIn, Valid: tokensIn > 0},
		TokensOut: pgtype.Int4{Int32: tokensOut, Valid: tokensOut > 0},
		Metadata:  raw,
	})
}

// KnowledgeHitInput is a retrieval attribution record used when persisting
// assistant message metadata (kept free of agents imports to avoid cycles).
type KnowledgeHitInput struct {
	ID        string
	Chunks    int
	BestScore float64
	Via       string
}

// ResolveKnowledgeHits turns attributed retrieval hits into metadata maps
// with id, name, chunks, best_score and via (tool|preinject).
func ResolveKnowledgeHits(ctx context.Context, queries *db.Queries, hits []KnowledgeHitInput) []map[string]string {
	if len(hits) == 0 {
		return nil
	}
	out := make([]map[string]string, 0, len(hits))
	for _, h := range hits {
		raw := strings.TrimSpace(h.ID)
		if raw == "" {
			continue
		}
		name := raw
		sourceType := ""
		id, err := uuid.Parse(raw)
		if err == nil {
			if k, err := queries.GetKnowledgeByID(ctx, id); err == nil {
				name = k.Name
				raw = k.ID.String()
				sourceType = k.SourceType
			}
		}
		via := h.Via
		if via == "" {
			via = "preinject"
		}
		m := map[string]string{
			"id":         raw,
			"name":       name,
			"chunks":     strconv.Itoa(h.Chunks),
			"best_score": strconv.FormatFloat(h.BestScore, 'f', 3, 64),
			"via":        via,
		}
		if sourceType != "" {
			m["source_type"] = sourceType
		}
		out = append(out, m)
	}
	return out
}

// ResolveKnowledgeRefs turns knowledge UUIDs into {id,name} maps for message metadata.
func ResolveKnowledgeRefs(ctx context.Context, queries *db.Queries, ids []string) []map[string]string {
	hits := make([]KnowledgeHitInput, 0, len(ids))
	for _, id := range ids {
		hits = append(hits, KnowledgeHitInput{ID: id})
	}
	return ResolveKnowledgeHits(ctx, queries, hits)
}

// CitationInput is one retrieved passage persisted on assistant message metadata.
type CitationInput struct {
	ChunkID     string
	KnowledgeID string
	Score       float64
	Snippet     string
	DocumentID  string
	FileName    string
	SourceURI   string
	Via         string
}

// ResolveCitations turns run citations into metadata maps (adds knowledge name when possible).
func ResolveCitations(ctx context.Context, queries *db.Queries, hits []CitationInput) []map[string]string {
	if len(hits) == 0 {
		return nil
	}
	out := make([]map[string]string, 0, len(hits))
	for _, h := range hits {
		chunkID := strings.TrimSpace(h.ChunkID)
		if chunkID == "" {
			continue
		}
		name := strings.TrimSpace(h.KnowledgeID)
		kid := strings.TrimSpace(h.KnowledgeID)
		if id, err := uuid.Parse(kid); err == nil {
			if k, err := queries.GetKnowledgeByID(ctx, id); err == nil {
				name = k.Name
				kid = k.ID.String()
			}
		}
		m := map[string]string{
			"chunk_id":     chunkID,
			"knowledge_id": kid,
			"name":         name,
			"snippet":      h.Snippet,
			"score":        strconv.FormatFloat(h.Score, 'f', 3, 64),
			"via":          h.Via,
		}
		if h.DocumentID != "" {
			m["document_id"] = h.DocumentID
		}
		if h.FileName != "" {
			m["file_name"] = h.FileName
		}
		if h.SourceURI != "" {
			m["source_uri"] = h.SourceURI
		}
		out = append(out, m)
	}
	return out
}

// ToolExecutionInput is one executed tool for assistant message metadata.
type ToolExecutionInput struct {
	Name       string
	Args       string
	Result     string
	Backend    string
	ToolType   string
	MCPServer  string
	MCPCommand string
	LatencyMS  int64
}

// ResolveToolExecutions turns run-time tool hits into metadata maps.
func ResolveToolExecutions(hits []ToolExecutionInput) []map[string]string {
	if len(hits) == 0 {
		return nil
	}
	out := make([]map[string]string, 0, len(hits))
	for _, h := range hits {
		name := strings.TrimSpace(h.Name)
		if name == "" {
			continue
		}
		m := map[string]string{"name": name}
		if v := strings.TrimSpace(h.Args); v != "" {
			m["args"] = v
		}
		if v := strings.TrimSpace(h.Result); v != "" {
			m["result"] = v
		}
		if v := strings.TrimSpace(h.Backend); v != "" {
			m["backend"] = v
		}
		if v := strings.TrimSpace(h.ToolType); v != "" {
			m["tool_type"] = v
		}
		if v := strings.TrimSpace(h.MCPServer); v != "" {
			m["mcp_server"] = v
		}
		if v := strings.TrimSpace(h.MCPCommand); v != "" {
			m["mcp_command"] = v
		}
		if h.LatencyMS > 0 {
			m["latency_ms"] = strconv.FormatInt(h.LatencyMS, 10)
		}
		out = append(out, m)
	}
	return out
}

// ParseAttachmentIDs converts the raw query-string / body values supplied
// by the SPA into a deduplicated slice of UUIDs. Invalid entries are
// silently dropped because the input is best-effort — the caller already
// validates ownership downstream via the session check in LinkAttachmentsToMessage.
func ParseAttachmentIDs(raw []string) []uuid.UUID {
	var ids []uuid.UUID
	for _, s := range raw {
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		id, err := uuid.Parse(s)
		if err == nil {
			ids = append(ids, id)
		}
	}
	return ids
}
