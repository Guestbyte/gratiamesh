package agentrun

import (
	"context"
	"os"
	"testing"

	"gratia/internal/agents"
	"gratia/internal/auth"
	"gratia/internal/db"
	"gratia/internal/resourceacl"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func hasTool(list []agents.Tool, name string) bool {
	for _, t := range list {
		if t.Name == name {
			return true
		}
	}
	return false
}

func TestBuildToolset_EnforcesGraphAndDataProductACL(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("DATABASE_URL not set")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, url)
	if err != nil || pool.Ping(ctx) != nil {
		t.Skip("postgres unavailable")
	}
	defer pool.Close()
	prev := db.Pool
	db.Pool = pool
	t.Cleanup(func() { db.Pool = prev })
	q := db.New(pool)
	resourceacl.InvalidateAllResourceACL()

	suffix := uuid.NewString()[:8]
	createUser := func(tag string) uuid.UUID {
		var id uuid.UUID
		if err := pool.QueryRow(ctx, `INSERT INTO gratia.users (email, name, password_hash, enabled) VALUES ($1, $2, 'x', true) RETURNING id`,
			"ar_acl_"+tag+"_"+suffix+"@test.local", "AR "+tag).Scan(&id); err != nil {
			t.Fatalf("insert user: %v", err)
		}
		t.Cleanup(func() { _, _ = pool.Exec(context.Background(), `DELETE FROM gratia.users WHERE id = $1`, id) })
		return id
	}
	uRead := createUser("read")
	uWrite := createUser("write")
	uDenied := createUser("denied")

	// Restricted graph knowledge collection
	gRow, err := q.CreateGraphKnowledgeCollection(ctx, db.CreateGraphKnowledgeCollectionParams{
		Name:        "ar_graph_" + suffix,
		Slug:        "ar-graph-" + suffix,
		GraphConfig: []byte("{}"),
	})
	if err != nil {
		t.Fatalf("insert graph knowledge: %v", err)
	}
	graphKID := gRow.ID
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM gratia.resource_acl WHERE resource_id = $1`, graphKID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM gratia.knowledge WHERE id = $1`, graphKID)
		resourceacl.InvalidateResourceACL(resourceacl.TypeKnowledge, graphKID)
	})
	if err := q.InsertResourceACL(ctx, db.InsertResourceACLParams{
		ResourceType: resourceacl.TypeKnowledge, ResourceID: graphKID,
		SubjectType: "user", SubjectID: uRead, AccessLevel: resourceacl.LevelRead,
	}); err != nil {
		t.Fatalf("insert graph acl: %v", err)
	}
	resourceacl.InvalidateResourceACL(resourceacl.TypeKnowledge, graphKID)

	// Restricted Data Product: uRead=read, uWrite=write
	var dpID uuid.UUID
	if err := pool.QueryRow(ctx, `INSERT INTO gratia.data_products (name, display_name, status, kind, source_type) VALUES ($1, $1, 'production', 'entity', 'knowledge') RETURNING id`,
		"ar_dp_"+suffix).Scan(&dpID); err != nil {
		t.Fatalf("insert dp: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM gratia.resource_acl WHERE resource_id = $1`, dpID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM gratia.data_products WHERE id = $1`, dpID)
		resourceacl.InvalidateResourceACL(resourceacl.TypeDataProduct, dpID)
	})
	for _, p := range []db.InsertResourceACLParams{
		{ResourceType: resourceacl.TypeDataProduct, ResourceID: dpID, SubjectType: "user", SubjectID: uRead, AccessLevel: resourceacl.LevelRead},
		{ResourceType: resourceacl.TypeDataProduct, ResourceID: dpID, SubjectType: "user", SubjectID: uWrite, AccessLevel: resourceacl.LevelWrite},
	} {
		if err := q.InsertResourceACL(ctx, p); err != nil {
			t.Fatalf("insert dp acl: %v", err)
		}
	}
	resourceacl.InvalidateResourceACL(resourceacl.TypeDataProduct, dpID)

	agent := db.GratiaAgent{
		ID:             uuid.New(),
		Name:           "acl_test_agent",
		KnowledgeIds:   []uuid.UUID{graphKID},
		DataProductIds: []uuid.UUID{dpID},
	}

	// Anonymous context -> fail-closed: neither graph nor record tools registered.
	anonTools, _, _ := BuildToolset(ctx, q, agent, nil, nil, uuid.Nil, "")
	if hasTool(anonTools, "search_graph_nodes") || hasTool(anonTools, "list_records") {
		t.Fatalf("anonymous ctx should fail closed, got tools: %v", anonTools)
	}

	// Denied user -> neither graph nor record tools registered.
	deniedTools, _, _ := BuildToolset(auth.ContextWithUserID(ctx, uDenied), q, agent, nil, nil, uuid.Nil, "")
	if hasTool(deniedTools, "search_graph_nodes") || hasTool(deniedTools, "list_records") {
		t.Fatalf("denied user should not get graph or record tools")
	}

	// Reader user -> gets graph + read-only record tools, NO upsert_record/delete_record.
	readTools, _, _ := BuildToolset(auth.ContextWithUserID(ctx, uRead), q, agent, nil, nil, uuid.Nil, "")
	if !hasTool(readTools, "search_graph_nodes") || !hasTool(readTools, "list_records") {
		var names []string
		for _, tl := range readTools {
			names = append(names, tl.Name)
		}
		t.Fatalf("reader should get search_graph_nodes and list_records, got=%v", names)
	}
	if hasTool(readTools, "upsert_record") || hasTool(readTools, "delete_record") {
		t.Fatalf("reader must not get write record tools")
	}

	// Writer user -> gets record write tools, NO search_graph_nodes (not in graph ACL).
	writeTools, _, _ := BuildToolset(auth.ContextWithUserID(ctx, uWrite), q, agent, nil, nil, uuid.Nil, "")
	if hasTool(writeTools, "search_graph_nodes") {
		t.Fatalf("writer not in graph ACL should not get search_graph_nodes")
	}
	if !hasTool(writeTools, "list_records") || !hasTool(writeTools, "upsert_record") || !hasTool(writeTools, "delete_record") {
		t.Fatalf("writer with access_level=write should get upsert_record and delete_record")
	}
}
