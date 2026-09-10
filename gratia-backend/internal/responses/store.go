package responses

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"gratia/internal/db"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

var (
	ErrResponseNotFound = errors.New("response not found")
	ErrResponseExpired  = errors.New("response expired")
)

// RecordParams holds fields for persisting a completed response.
type RecordParams struct {
	PublicID       string
	UserID         uuid.UUID
	AgentID        uuid.NullUUID
	LLMID          uuid.NullUUID
	ConversationID uuid.NullUUID
	ModelPublic    string
	Status         string
	InputJSON      []byte
	OutputJSON     []byte
	UsageJSON      []byte
	MessagesAfter  []byte
	ExpiresAt      time.Time
}

// InsertRecord persists a response_records row.
func InsertRecord(ctx context.Context, q *db.Queries, p RecordParams) (db.GratiaResponseRecord, error) {
	if q == nil {
		return db.GratiaResponseRecord{}, errors.New("queries nil")
	}
	return q.InsertResponseRecord(ctx, db.InsertResponseRecordParams{
		PublicID:       p.PublicID,
		UserID:         p.UserID,
		AgentID:        p.AgentID,
		LLMID:          p.LLMID,
		ConversationID: p.ConversationID,
		ModelPublic:    p.ModelPublic,
		Status:         p.Status,
		InputJSON:      p.InputJSON,
		OutputJSON:     p.OutputJSON,
		UsageJSON:      p.UsageJSON,
		MessagesAfter:  p.MessagesAfter,
		ExpiresAt:      pgtype.Timestamptz{Time: p.ExpiresAt, Valid: true},
	})
}

// LoadHistoryForUser loads messages_after for previous_response_id chain.
func LoadHistoryForUser(ctx context.Context, q *db.Queries, publicID string, userID uuid.UUID) ([]byte, uuid.NullUUID, uuid.NullUUID, error) {
	rec, err := q.GetLatestResponseRecordByPublicIDForUser(ctx, db.GetLatestResponseRecordByPublicIDForUserParams{
		PublicID: publicID,
		UserID:   userID,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, uuid.NullUUID{}, uuid.NullUUID{}, ErrResponseNotFound
		}
		return nil, uuid.NullUUID{}, uuid.NullUUID{}, fmt.Errorf("load response history: %w", err)
	}
	return rec.MessagesAfter, rec.AgentID, rec.ConversationID, nil
}

// GetRecordForUser returns a stored response for GET lifecycle.
func GetRecordForUser(ctx context.Context, q *db.Queries, publicID string, userID uuid.UUID) (db.GratiaResponseRecord, error) {
	rec, err := q.GetResponseRecordByPublicIDForUser(ctx, db.GetResponseRecordByPublicIDForUserParams{
		PublicID: publicID,
		UserID:   userID,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return db.GratiaResponseRecord{}, ErrResponseNotFound
		}
		return db.GratiaResponseRecord{}, err
	}
	if rec.ExpiresAt.Valid && rec.ExpiresAt.Time.Before(time.Now()) {
		return db.GratiaResponseRecord{}, ErrResponseExpired
	}
	return rec, nil
}

// RecordToResponseJSON rebuilds OpenAI Response shape from PG row.
func RecordToResponseJSON(rec db.GratiaResponseRecord) ([]byte, error) {
	var output any
	if len(rec.OutputJSON) > 0 {
		_ = json.Unmarshal(rec.OutputJSON, &output)
	}
	var usage UsageBlock
	if len(rec.UsageJSON) > 0 {
		_ = json.Unmarshal(rec.UsageJSON, &usage)
	}
	obj := map[string]any{
		"id":     rec.PublicID,
		"object": "response",
		"status": rec.Status,
		"model":  rec.ModelPublic,
		"output": output,
		"usage":  usage,
	}
	if rec.CreatedAt.Valid {
		obj["created_at"] = rec.CreatedAt.Time.Unix()
	}
	return json.Marshal(obj)
}

// DefaultExpiresAt is the TTL for stored responses (30 days).
func DefaultExpiresAt(now time.Time) time.Time {
	return now.Add(30 * 24 * time.Hour)
}
