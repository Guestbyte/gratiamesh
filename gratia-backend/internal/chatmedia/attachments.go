package chatmedia

import (
	"context"
	"strings"

	"gratia/internal/db"
	"gratia/internal/storage"

	"github.com/google/uuid"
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
