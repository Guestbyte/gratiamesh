package tools

import (
	"bytes"
	"context"
	"os"
	"testing"

	"gratia/internal/db"
	"gratia/internal/storage"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestArchiveChatAttachmentBestEffortAndBackfill(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("DATABASE_URL not set")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	prev := db.Pool
	db.Pool = pool
	t.Cleanup(func() { db.Pool = prev })
	prevStore := storage.Default()
	storage.SetDefault(storage.NewMapStore())
	t.Cleanup(func() { storage.SetDefault(prevStore) })

	q := db.New(pool)
	u, err := q.CreateUser(ctx, db.CreateUserParams{
		Email: "archauto-" + uuid.NewString() + "@example.test",
		Name:  "ArchiveAuto", PasswordHash: "test", Role: "user",
	})
	if err != nil {
		t.Fatal(err)
	}
	llm, session := uuid.New(), uuid.New()
	a1, a2, a3 := uuid.New(), uuid.New(), uuid.New()
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, "DELETE FROM gratia.knowledge WHERE owner_user_id=$1", u.ID)
		_, _ = pool.Exec(ctx, "DELETE FROM gratia.llms WHERE id=$1", llm)
		_ = q.DeleteUser(ctx, u.ID)
	})
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec("INSERT INTO gratia.llms (id,name,provider,model_name,enabled,extra) VALUES ($1,$2,'azure',$2,true,'{\"gm\":{\"type\":\"embeddings\"}}')", llm, "archauto-"+llm.String())
	exec("INSERT INTO gratia.chat_sessions (id,user_id,llm_id) VALUES ($1,$2,$3)", session, u.ID, llm)
	for _, id := range []uuid.UUID{a1, a2, a3} {
		key := "chat/" + id.String() + "/f.pdf"
		if err := storage.Default().Put(ctx, key, "application/pdf", []byte("%PDF-1.4 "+id.String())); err != nil {
			t.Fatal(err)
		}
		exec("INSERT INTO gratia.chat_attachments (id,session_id,user_id,file_name,content_type,file_size,storage_key) VALUES ($1,$2,$3,'f.pdf','application/pdf',10,$4)", id, session, u.ID, key)
	}
	count := func() int {
		var n int
		if err := pool.QueryRow(ctx, "SELECT count(*) FROM gratia.knowledge WHERE owner_user_id=$1", u.ID).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}

	// Upload-time archive, idempotent on repeat and on later upsert_record.
	att, err := q.GetChatAttachmentForSession(ctx, db.GetChatAttachmentForSessionParams{ID: a1, SessionID: session})
	if err != nil {
		t.Fatal(err)
	}
	ArchiveChatAttachmentBestEffort(ctx, q, att)
	ArchiveSessionChatAttachments(ctx, q, session, []uuid.UUID{a1})
	first, err := archiveChatAttachmentFor(ctx, q, u.ID, att)
	if err != nil {
		t.Fatal(err)
	}
	if count() != 1 {
		t.Fatalf("expected 1 archived document, got %d", count())
	}
	var kid uuid.UUID
	if err := pool.QueryRow(ctx, "SELECT k.id FROM gratia.knowledge k JOIN gratia.knowledge_documents d ON d.knowledge_id=k.id WHERE d.source_uri=$1", "chat-attachment://"+a1.String()).Scan(&kid); err != nil {
		t.Fatal(err)
	}
	if kid != first.DocumentID {
		t.Fatalf("dedup returned %s, stored %s", first.DocumentID, kid)
	}

	// Failure (missing object) is swallowed.
	missing := att
	missing.ID = uuid.New()
	missing.StorageKey = "chat/does-not-exist"
	ArchiveChatAttachmentBestEffort(ctx, q, missing)
	if count() != 1 {
		t.Fatalf("failed archive must not create documents, got %d", count())
	}

	// Backfill: dry-run writes nothing, real run archives the rest, rerun skips all.
	var out bytes.Buffer
	if _, err := backfillChatAttachments(ctx, q, u.ID, uuid.Nil, uuid.Nil, true, &out); err != nil {
		t.Fatal(err)
	}
	if count() != 1 {
		t.Fatalf("dry-run wrote documents: %d", count())
	}
	if _, err := backfillChatAttachments(ctx, q, u.ID, uuid.Nil, uuid.Nil, false, &out); err != nil {
		t.Fatal(err)
	}
	if count() != 3 {
		t.Fatalf("backfill expected 3 documents, got %d\n%s", count(), out.String())
	}
	if _, err := backfillChatAttachments(ctx, q, u.ID, uuid.Nil, uuid.Nil, false, &out); err != nil {
		t.Fatal(err)
	}
	if count() != 3 {
		t.Fatalf("backfill rerun duplicated documents: %d", count())
	}
	t.Log(out.String())
}
