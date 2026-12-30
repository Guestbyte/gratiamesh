package resourceacl

import (
	"context"
	"os"
	"testing"

	"gratia/internal/auth"
	"gratia/internal/db"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestACLCountCache(t *testing.T) {
	InvalidateAllResourceACL()
	id := uuid.New()
	storeACLCount(TypeAgent, id, 0)
	n, ok := cachedACLCount(TypeAgent, id)
	if !ok || n != 0 {
		t.Fatalf("cache miss: %v %d", ok, n)
	}
	InvalidateResourceACL(TypeAgent, id)
	if _, ok := cachedACLCount(TypeAgent, id); ok {
		t.Fatal("expected invalidate to clear count")
	}
}

func TestOpenWhenNoDB(t *testing.T) {
	ok, err := Visible(context.Background(), nil, TypeAgent, uuid.New(), uuid.New())
	if err != nil || !ok {
		t.Fatalf("nil queries should stay open: %v %v", ok, err)
	}
	agents := []db.GratiaAgent{{ID: uuid.New(), Name: "a"}}
	got, err := FilterAgents(context.Background(), nil, agents)
	if err != nil || len(got) != 1 {
		t.Fatalf("filter without db: %v %v", got, err)
	}
	ids := []uuid.UUID{uuid.New()}
	filtered, err := FilterKnowledgeIDs(context.Background(), nil, ids)
	if err != nil || len(filtered) != 1 {
		t.Fatalf("ids without db: %v %v", filtered, err)
	}
	dps, err := FilterDataProductIDs(context.Background(), nil, ids)
	if err != nil || len(dps) != 1 {
		t.Fatalf("dp ids without db: %v %v", dps, err)
	}
	w, err := CanWriteDataProduct(context.Background(), nil, ids[0])
	if err != nil || w {
		t.Fatalf("can write without db must be false: %v %v", w, err)
	}
}

func TestResourceACLV1AgilDB(t *testing.T) {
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
	q := db.New(pool)
	InvalidateAllResourceACL()

	suffix := uuid.NewString()[:8]
	var uReader, uWriter, uGroupMember, uOutsider, uOwner, grpID, dpOpenID, dpRestrictedID uuid.UUID
	createUser := func(tag string) uuid.UUID {
		var id uuid.UUID
		if err := pool.QueryRow(ctx, `INSERT INTO gratia.users (email, name, password_hash, enabled) VALUES ($1, $2, 'x', true) RETURNING id`,
			"acl_"+tag+"_"+suffix+"@test.local", "ACL "+tag).Scan(&id); err != nil {
			t.Fatalf("insert user %s: %v", tag, err)
		}
		t.Cleanup(func() { _, _ = pool.Exec(context.Background(), `DELETE FROM gratia.users WHERE id = $1`, id) })
		return id
	}
	uReader = createUser("reader")
	uWriter = createUser("writer")
	uGroupMember = createUser("grpmember")
	uOutsider = createUser("outsider")
	uOwner = createUser("owner")

	if err := pool.QueryRow(ctx, `INSERT INTO gratia.user_groups (name, description) VALUES ($1, 'test') RETURNING id`,
		"acl_grp_"+suffix).Scan(&grpID); err != nil {
		t.Fatalf("insert group: %v", err)
	}
	t.Cleanup(func() { _, _ = pool.Exec(context.Background(), `DELETE FROM gratia.user_groups WHERE id = $1`, grpID) })
	if _, err := pool.Exec(ctx, `INSERT INTO gratia.user_group_members (group_id, user_id) VALUES ($1, $2)`, grpID, uGroupMember); err != nil {
		t.Fatalf("insert group member: %v", err)
	}

	createDP := func(name string, owner *uuid.UUID) uuid.UUID {
		var id uuid.UUID
		if err := pool.QueryRow(ctx, `INSERT INTO gratia.data_products (name, display_name, status, kind, source_type, owner_user_id) VALUES ($1, $1, 'production', 'entity', 'knowledge', $2) RETURNING id`,
			name, owner).Scan(&id); err != nil {
			t.Fatalf("insert dp %s: %v", name, err)
		}
		t.Cleanup(func() {
			_, _ = pool.Exec(context.Background(), `DELETE FROM gratia.resource_acl WHERE resource_id = $1`, id)
			_, _ = pool.Exec(context.Background(), `DELETE FROM gratia.data_products WHERE id = $1`, id)
			InvalidateResourceACL(TypeDataProduct, id)
		})
		return id
	}
	dpOpenID = createDP("dp_open_"+suffix, nil)
	dpRestrictedID = createDP("dp_restricted_"+suffix, &uOwner)

	// 1. Deny by default: DP without ACL rows is closed to anonymous and non-owner users.
	if ok, err := Visible(ctx, q, TypeDataProduct, dpOpenID, uuid.Nil); err != nil || ok {
		t.Fatalf("no-ACL DP without user must fail closed: ok=%v err=%v", ok, err)
	}

	// 2. Add ACL entries to dpRestrictedID: uReader=read, uWriter=write, grpID=write.
	for _, p := range []db.InsertResourceACLParams{
		{ResourceType: TypeDataProduct, ResourceID: dpRestrictedID, SubjectType: "user", SubjectID: uReader, AccessLevel: LevelRead},
		{ResourceType: TypeDataProduct, ResourceID: dpRestrictedID, SubjectType: "user", SubjectID: uWriter, AccessLevel: LevelWrite},
		{ResourceType: TypeDataProduct, ResourceID: dpRestrictedID, SubjectType: "group", SubjectID: grpID, AccessLevel: LevelWrite},
	} {
		if err := q.InsertResourceACL(ctx, p); err != nil {
			t.Fatalf("insert acl: %v", err)
		}
	}
	InvalidateResourceACL(TypeDataProduct, dpRestrictedID)

	// 3. Fail-closed when ACL exists and NO user is in context.
	if ok, err := Visible(ctx, q, TypeDataProduct, dpRestrictedID, uOwner); err != nil || ok {
		t.Fatalf("restricted DP without user must fail closed: ok=%v err=%v", ok, err)
	}
	gotAnon, err := FilterDataProductIDs(ctx, q, []uuid.UUID{dpOpenID, dpRestrictedID})
	if err != nil || len(gotAnon) != 0 {
		t.Fatalf("FilterDataProductIDs without user = %v, err=%v (want empty under deny-by-default)", gotAnon, err)
	}
	if w, err := CanWriteDataProduct(ctx, q, dpRestrictedID); err != nil || w {
		t.Fatalf("CanWriteDataProduct without user must be false: w=%v err=%v", w, err)
	}

	// 4. Outsider sees neither no-ACL DP nor restricted DP, cannot write.
	outsiderCtx := auth.ContextWithUserID(ctx, uOutsider)
	gotOut, err := FilterDataProductIDs(outsiderCtx, q, []uuid.UUID{dpOpenID, dpRestrictedID})
	if err != nil || len(gotOut) != 0 {
		t.Fatalf("outsider DPs = %v err=%v (want empty)", gotOut, err)
	}
	if w, err := CanWriteDataProduct(outsiderCtx, q, dpRestrictedID); err != nil || w {
		t.Fatalf("outsider write must be false: w=%v err=%v", w, err)
	}

	// 5. Reader sees restricted DP, but CanWriteDataProduct is false.
	readerCtx := auth.ContextWithUserID(ctx, uReader)
	gotRead, err := FilterDataProductIDs(readerCtx, q, []uuid.UUID{dpRestrictedID})
	if err != nil || len(gotRead) != 1 {
		t.Fatalf("reader should see restricted DP: %v err=%v", gotRead, err)
	}
	if w, err := CanWriteDataProduct(readerCtx, q, dpRestrictedID); err != nil || w {
		t.Fatalf("read-only user must not have write: w=%v err=%v", w, err)
	}

	// 6. Direct writer and group-member writer see DP AND have write.
	for name, u := range map[string]uuid.UUID{"direct_writer": uWriter, "group_writer": uGroupMember} {
		uctx := auth.ContextWithUserID(ctx, u)
		vis, err := FilterDataProductIDs(uctx, q, []uuid.UUID{dpRestrictedID})
		if err != nil || len(vis) != 1 {
			t.Fatalf("%s visibility failed: %v %v", name, vis, err)
		}
		w, err := CanWriteDataProduct(uctx, q, dpRestrictedID)
		if err != nil || !w {
			t.Fatalf("%s expected write=true: w=%v err=%v", name, w, err)
		}
	}

	// 7. Owner sees restricted DP even without an explicit ACL row.
	ownerCtx := auth.ContextWithUserID(ctx, uOwner)
	if vis, err := FilterDataProductIDs(ownerCtx, q, []uuid.UUID{dpRestrictedID}); err != nil || len(vis) != 1 {
		t.Fatalf("owner visibility failed: %v %v", vis, err)
	}

	// 8. rbac.manage (root) sees restricted DP.
	if rootUser, rerr := q.GetUserByEmail(ctx, "root"); rerr == nil {
		rootCtx := auth.ContextWithUserID(ctx, rootUser.ID)
		if vis, err := FilterDataProductIDs(rootCtx, q, []uuid.UUID{dpRestrictedID}); err != nil || len(vis) != 1 {
			t.Fatalf("rbac.manage visibility failed: %v %v", vis, err)
		}
	}
}
