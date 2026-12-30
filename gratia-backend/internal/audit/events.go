package audit

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"strings"

	"gratia/internal/agents"
	"gratia/internal/db"

	"github.com/google/uuid"
)

const maxAuditCitationIDs = 50

// ChatAnswer captures metadata for an audited chat response (hashes/IDs only, no free text).
type ChatAnswer struct {
	AgentID    uuid.UUID
	SessionID  uuid.UUID
	LLMID      uuid.UUID
	Model      string
	AnswerText string
	Citations  []agents.CitationHit
	Channel    string
}

// SHA256Hex returns the lowercase hex SHA-256 digest of s.
func SHA256Hex(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

// RecordChatAnswer inserts an append-only audit row for a completed chat answer.
func RecordChatAnswer(ctx context.Context, q *db.Queries, ev ChatAnswer) {
	if q == nil {
		return
	}
	detail := map[string]interface{}{
		"answer_sha256": SHA256Hex(ev.AnswerText),
		"answer_bytes":  len(ev.AnswerText),
	}
	if ev.AgentID != uuid.Nil {
		detail["agent_id"] = ev.AgentID.String()
	}
	if ev.SessionID != uuid.Nil {
		detail["session_id"] = ev.SessionID.String()
	}
	if ev.LLMID != uuid.Nil {
		detail["llm_id"] = ev.LLMID.String()
	}
	if m := strings.TrimSpace(ev.Model); m != "" {
		detail["model"] = m
	}
	if ch := strings.TrimSpace(ev.Channel); ch != "" {
		detail["channel"] = ch
	}
	docIDs, chunkIDs := citationIDs(ev.Citations)
	if len(docIDs) > 0 {
		detail["document_ids"] = docIDs
	}
	if len(chunkIDs) > 0 {
		detail["chunk_ids"] = chunkIDs
	}

	resType := "chat_session"
	resID := ""
	if ev.SessionID != uuid.Nil {
		resID = ev.SessionID.String()
	} else if ev.AgentID != uuid.Nil {
		resType = "agent"
		resID = ev.AgentID.String()
	}
	Record(ctx, q, Event{
		Action:       "chat.answer",
		ResourceType: resType,
		ResourceID:   resID,
		Detail:       detail,
	})
}

func citationIDs(hits []agents.CitationHit) (docIDs, chunkIDs []string) {
	if len(hits) == 0 {
		return nil, nil
	}
	seenDocs := make(map[string]struct{}, len(hits))
	seenChunks := make(map[string]struct{}, len(hits))
	for _, h := range hits {
		if id := strings.TrimSpace(h.DocumentID); id != "" && len(docIDs) < maxAuditCitationIDs {
			if _, ok := seenDocs[id]; !ok {
				seenDocs[id] = struct{}{}
				docIDs = append(docIDs, id)
			}
		}
		if id := strings.TrimSpace(h.ChunkID); id != "" && len(chunkIDs) < maxAuditCitationIDs {
			if _, ok := seenChunks[id]; !ok {
				seenChunks[id] = struct{}{}
				chunkIDs = append(chunkIDs, id)
			}
		}
	}
	return docIDs, chunkIDs
}
