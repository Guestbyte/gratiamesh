package llmgateway

import (
	"context"
	"errors"
	"strings"
	"testing"

	"gratia/internal/auth"
	"gratia/internal/db"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type ingestionUsageDB struct {
	db.DBTX
	users    []uuid.UUID // actor, owner, admin
	inserted []interface{}
	failUser bool
}

type ingestionUsageRow func(...any) error

func (f ingestionUsageRow) Scan(dest ...any) error { return f(dest...) }

func (f *ingestionUsageDB) QueryRow(_ context.Context, sql string, args ...interface{}) pgx.Row {
	switch {
	case strings.Contains(sql, "FROM gratia.users"):
		return ingestionUsageRow(func(dest ...any) error {
			if f.failUser {
				return errors.New("no user")
			}
			id := f.users[2]
			if args[0].(uuid.UUID) == f.users[0] {
				id = f.users[0]
			} else if args[1].(uuid.UUID) == f.users[1] {
				id = f.users[1]
			}
			*dest[0].(*uuid.UUID) = id
			return nil
		})
	case strings.Contains(sql, "INSERT INTO gratia.usage_log"):
		f.inserted = args
		return ingestionUsageRow(func(...any) error { return nil })
	default:
		return ingestionUsageRow(func(...any) error { return errors.New("no pricing") })
	}
}

func TestRecordIngestionPoolUsage(t *testing.T) {
	actor, owner, admin, modelID := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	tests := []struct {
		name  string
		ctx   context.Context
		owner uuid.NullUUID
		want  uuid.UUID
		meta  string
	}{
		{"ocr caller", auth.ContextWithUserID(context.Background(), actor), uuid.NullUUID{UUID: owner, Valid: true}, actor, `{"source":"ocr"}`},
		{"ocr owner", context.Background(), uuid.NullUUID{UUID: owner, Valid: true}, owner, `{"source":"ocr"}`},
		{"background ingestion admin", context.Background(), uuid.NullUUID{}, admin, `{"source":"knowledge_di"}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := &ingestionUsageDB{users: []uuid.UUID{actor, owner, admin}}
			err := RecordIngestionPoolUsage(tt.ctx, db.New(f), tt.owner, db.InsertUsageLogParams{
				LLMID:    uuid.NullUUID{UUID: modelID, Valid: true},
				Model:    "pool",
				TokensIn: 3,
				Metadata: []byte(tt.meta),
			})
			if err != nil {
				t.Fatal(err)
			}
			a := f.inserted
			if len(a) != 15 {
				t.Fatalf("usage not inserted: %#v", a)
			}
			if a[0] != tt.want || a[1] != (uuid.NullUUID{UUID: modelID, Valid: true}) || a[4] != "chat" || a[10] != "raw" {
				t.Fatalf("invalid usage fields: user=%v llm=%v operation=%v source=%v", a[0], a[1], a[4], a[10])
			}
			if string(a[8].([]byte)) != tt.meta {
				t.Fatalf("metadata changed: %s", a[8])
			}
		})
	}

	f := &ingestionUsageDB{failUser: true}
	if err := RecordIngestionPoolUsage(context.Background(), db.New(f), uuid.NullUUID{}, db.InsertUsageLogParams{}); err == nil || f.inserted != nil {
		t.Fatalf("expected no insert without a user, err=%v", err)
	}
}
