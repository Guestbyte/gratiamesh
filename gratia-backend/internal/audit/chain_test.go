package audit_test

import (
	"context"
	"os"
	"sync"
	"testing"
	"time"

	"gratia/internal/agents"
	"gratia/internal/audit"
	"gratia/internal/db"
	"gratia/internal/rbac"
	"gratia/internal/resourceacl"
	"gratia/internal/auth"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

func openAuditTestPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("DATABASE_URL not set")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, url)
	if err != nil || pool.Ping(ctx) != nil {
		t.Skip("postgres unavailable")
	}
	t.Cleanup(pool.Close)
	prev := db.Pool
	db.Pool = pool
	t.Cleanup(func() { db.Pool = prev })
	if err := db.RunMigrations(ctx); err != nil {
		t.Fatalf("RunMigrations: %v", err)
	}
	return pool
}

func TestAuditHashChain_AppendOnly_Concurrency_Verify(t *testing.T) {
	pool := openAuditTestPool(t)
	ctx := context.Background()
	q := db.New(pool)

	// Concurrent inserts must serialize cleanly without sequence/hash breaks.
	var wg sync.WaitGroup
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			audit.RecordChatAnswer(ctx, q, audit.ChatAnswer{
				AgentID:    uuid.New(),
				SessionID:  uuid.New(),
				Model:      "test-model",
				AnswerText: "hello world",
				Citations:  []agents.CitationHit{{DocumentID: uuid.NewString(), ChunkID: uuid.NewString()}},
				Channel:    "test",
			})
		}()
	}
	wg.Wait()

	// Direct UPDATE and DELETE must be blocked by the immutability trigger.
	var anyID uuid.UUID
	if err := pool.QueryRow(ctx, "SELECT id FROM gratia.audit_events ORDER BY seq DESC LIMIT 1").Scan(&anyID); err != nil {
		t.Fatalf("fetch latest audit row: %v", err)
	}
	if _, err := pool.Exec(ctx, "UPDATE gratia.audit_events SET summary = 'tampered' WHERE id = $1", anyID); err == nil {
		t.Fatal("expected UPDATE on gratia.audit_events to be blocked")
	}
	if _, err := pool.Exec(ctx, "DELETE FROM gratia.audit_events WHERE id = $1", anyID); err == nil {
		t.Fatal("expected direct DELETE on gratia.audit_events to be blocked")
	}

	// Controlled retention purge with a far-past cutoff must succeed (0 rows) and keep chain valid.
	if _, err := q.PurgeAuditEventsOlderThan(ctx, pgtype.Timestamptz{Time: time.Date(1999, 1, 1, 0, 0, 0, 0, time.UTC), Valid: true}); err != nil {
		t.Fatalf("PurgeAuditEventsOlderThan: %v", err)
	}

	res, err := audit.VerifyChain(ctx, pool)
	if err != nil {
		t.Fatalf("VerifyChain: %v", err)
	}
	if !res.OK {
		t.Fatalf("chain broken at seq=%d id=%s: %s", res.BrokenSeq, res.BrokenID, res.BrokenReason)
	}
}

func TestAuditReadRestrictedAndDenyByDefaultBackfill(t *testing.T) {
	pool := openAuditTestPool(t)
	ctx := context.Background()
	q := db.New(pool)

	// Item 3: analyst and readonly must NOT have audit.read; admin and superadmin MUST.
	for _, tc := range []struct {
		role string
		want bool
	}{
		{"analyst", false},
		{"readonly", false},
		{"admin", true},
		{"superadmin", true},
	} {
		var has bool
		err := pool.QueryRow(ctx, `
			SELECT EXISTS (
				SELECT 1 FROM gratia.role_permissions rp
				JOIN gratia.roles r ON r.id = rp.role_id
				JOIN gratia.permissions p ON p.id = rp.permission_id
				WHERE r.name = $1 AND p.code = 'audit.read'
			)`, tc.role).Scan(&has)
		if err != nil {
			t.Fatalf("check role %s: %v", tc.role, err)
		}
		if has != tc.want {
			t.Fatalf("role %s audit.read = %v, want %v", tc.role, has, tc.want)
		}
	}

	// Item 2: new no-ACL collection is NOT visible to analyst; backfilled (all-users) collection IS visible.
	var analystID uuid.UUID
	if err := pool.QueryRow(ctx, `INSERT INTO gratia.users (email, name, password_hash, enabled) VALUES ($1, 'Analyst', 'x', true) RETURNING id`, "analyst-"+uuid.NewString()[:8]+"@test.local").Scan(&analystID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = pool.Exec(context.Background(), "DELETE FROM gratia.users WHERE id = $1", analystID) })
	_, _ = pool.Exec(ctx, "INSERT INTO gratia.user_roles (user_id, role_id) SELECT $1, id FROM gratia.roles WHERE name = 'analyst'", analystID)
	_, _ = pool.Exec(ctx, "INSERT INTO gratia.user_group_members (group_id, user_id) SELECT id, $1 FROM gratia.user_groups WHERE name = 'all-users'", analystID)
	rbac.Shared(q).InvalidateAll()

	var newKID, legacyKID uuid.UUID
	if err := pool.QueryRow(ctx, "INSERT INTO gratia.knowledge (name, slug, source_type, status) VALUES ($1, $1, 'files', 'ready') RETURNING id", "new-noacl-"+uuid.NewString()[:8]).Scan(&newKID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, "INSERT INTO gratia.knowledge (name, slug, source_type, status) VALUES ($1, $1, 'files', 'ready') RETURNING id", "legacy-acl-"+uuid.NewString()[:8]).Scan(&legacyKID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), "DELETE FROM gratia.resource_acl WHERE resource_id IN ($1, $2)", newKID, legacyKID)
		_, _ = pool.Exec(context.Background(), "DELETE FROM gratia.knowledge WHERE id IN ($1, $2)", newKID, legacyKID)
	})
	_, err := pool.Exec(ctx, "INSERT INTO gratia.resource_acl (resource_type, resource_id, subject_type, subject_id, access_level) SELECT 'knowledge', $1, 'group', id, 'read' FROM gratia.user_groups WHERE name = 'all-users'", legacyKID)
	if err != nil {
		t.Fatal(err)
	}
	resourceacl.InvalidateAllResourceACL()

	analystCtx := auth.ContextWithUserID(ctx, analystID)
	okNew, err := resourceacl.Visible(analystCtx, q, resourceacl.TypeKnowledge, newKID, uuid.Nil)
	if err != nil || okNew {
		t.Fatalf("new no-ACL collection visible to analyst = %v (err=%v), want false", okNew, err)
	}
	okLegacy, err := resourceacl.Visible(analystCtx, q, resourceacl.TypeKnowledge, legacyKID, uuid.Nil)
	if err != nil || !okLegacy {
		t.Fatalf("backfilled legacy collection visible to analyst = %v (err=%v), want true", okLegacy, err)
	}
}
