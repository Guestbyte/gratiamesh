package tools

import (
	"context"
	"os"
	"testing"

	"gratia/internal/agents"
	"gratia/internal/auth"
	"gratia/internal/db"
	"gratia/internal/storage"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestArchiveChatAttachmentUsesDefaultEmbedding(t *testing.T) {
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
		Email: "archive-" + uuid.NewString() + "@example.test",
		Name:  "Archive", PasswordHash: "test", Role: "user",
	})
	if err != nil {
		t.Fatal(err)
	}
	llm, session, att := uuid.New(), uuid.New(), uuid.New()
	model := "archive-" + llm.String()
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
	exec("INSERT INTO gratia.llm_providers (name, kind, enabled) VALUES ('azure', 'azure', true) ON CONFLICT (name) DO UPDATE SET enabled = true")
	exec("INSERT INTO gratia.llms (id,name,provider,model_name,enabled,extra,created_at) VALUES ($1,$2,'azure',$2,true,'{\"gm\":{\"type\":\"embeddings\"}}',now()+interval '1 hour')", llm, model)
	var previous *string
	if err := pool.QueryRow(ctx, "SELECT current_embedding_model FROM gratia.app_settings LIMIT 1").Scan(&previous); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = pool.Exec(ctx, "UPDATE gratia.app_settings SET current_embedding_model=$1", previous) })
	exec("UPDATE gratia.app_settings SET current_embedding_model=$1", "azure/"+model+"/3072")
	exec("INSERT INTO gratia.chat_sessions (id,user_id,llm_id) VALUES ($1,$2,$3)", session, u.ID, llm)
	key := "chat/" + att.String() + "/note.txt"
	if err := storage.Default().Put(ctx, key, "text/plain", []byte("archived text")); err != nil {
		t.Fatal(err)
	}
	exec("INSERT INTO gratia.chat_attachments (id,session_id,user_id,file_name,content_type,file_size,storage_key) VALUES ($1,$2,$3,'note.txt','text/plain',13,$4)", att, session, u.ID, key)

	callCtx := agents.WithToolInvocationScope(auth.ContextWithUserID(ctx, u.ID), agents.ToolInvocationScope{SessionID: session})
	archived, err := archiveChatAttachment(callCtx, CatalogToolDeps{Queries: q}, att.String())
	if err != nil {
		t.Fatal(err)
	}
	k, err := q.GetKnowledgeByID(ctx, archived.DocumentID)
	if err != nil {
		t.Fatal(err)
	}
	if !k.EmbeddingLLMID.Valid || k.EmbeddingLLMID.UUID != llm {
		t.Fatalf("archived embedding=%v, want %s", k.EmbeddingLLMID, llm)
	}
}
