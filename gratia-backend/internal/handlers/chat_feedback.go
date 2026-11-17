package handlers

import (
	"encoding/json"
	"net/http"
	"strings"

	"gratia/internal/auth"
	"gratia/internal/db"
	"gratia/internal/httpx"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type messageFeedbackRequest struct {
	Rating  *int32  `json:"rating"`
	Comment *string `json:"comment,omitempty"`
}

type messageFeedbackResponse struct {
	MessageID string  `json:"messageId"`
	Rating    *int32  `json:"rating"`
	Comment   *string `json:"comment,omitempty"`
}

// UpsertChatMessageFeedback sets or clears thumbs for an assistant message.
// rating 1|-1 upserts; omit/null rating deletes the row.
func UpsertChatMessageFeedback(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	queries := db.New(db.Pool)

	msgID, err := uuid.Parse(chi.URLParam(r, "msgId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid message id")
		return
	}
	userIDStr, err := auth.CurrentUserID(ctx)
	if err != nil {
		httpx.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	userID, err := uuid.Parse(userIDStr)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid user")
		return
	}

	msg, err := queries.GetChatMessageByID(ctx, msgID)
	if err != nil {
		if err == pgx.ErrNoRows {
			httpx.WriteError(w, http.StatusNotFound, "not found")
			return
		}
		httpx.WriteError(w, http.StatusInternalServerError, "load message")
		return
	}
	if msg.Role != "assistant" {
		httpx.WriteError(w, http.StatusBadRequest, "feedback only on assistant messages")
		return
	}
	if _, ok := requireSessionOwner(w, r, queries, msg.SessionID); !ok {
		return
	}

	var req messageFeedbackRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid json")
		return
	}

	msgRef := uuid.NullUUID{UUID: msgID, Valid: true}
	if req.Rating == nil {
		_ = queries.DeleteMessageFeedback(ctx, db.DeleteMessageFeedbackParams{
			UserID:    userID,
			MessageID: msgRef,
		})
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(messageFeedbackResponse{MessageID: msgID.String()})
		return
	}
	if *req.Rating != 1 && *req.Rating != -1 {
		httpx.WriteError(w, http.StatusBadRequest, "rating must be 1 or -1")
		return
	}

	comment := pgtype.Text{}
	if req.Comment != nil {
		c := strings.TrimSpace(*req.Comment)
		if len(c) > 2000 {
			c = c[:2000]
		}
		if c != "" {
			comment = pgtype.Text{String: c, Valid: true}
		}
	}

	row, err := queries.UpsertMessageFeedback(ctx, db.UpsertMessageFeedbackParams{
		UserID:    userID,
		MessageID: msgRef,
		Rating:    *req.Rating,
		Comment:   comment,
	})
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "save feedback")
		return
	}

	resp := messageFeedbackResponse{
		MessageID: msgID.String(),
		Rating:    &row.Rating,
	}
	if row.Comment.Valid {
		c := row.Comment.String
		resp.Comment = &c
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(resp)
}
