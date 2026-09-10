package rbac_test

import (
	"context"
	"os"
	"testing"

	"gratia/internal/db"
	"gratia/internal/rbac"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func testPool(t *testing.T) (*pgxpool.Pool, *db.Queries) {
	t.Helper()
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		url = "postgres://gratiamesh:gratiamesh@localhost:5432/gratiamesh?sslmode=disable&search_path=gratia,public"
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Skipf("postgres unavailable: %v", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		t.Skipf("postgres ping: %v", err)
	}
	return pool, db.New(pool)
}

func TestIntegrationGroupInheritedPermissions(t *testing.T) {
	pool, q := testPool(t)
	defer pool.Close()
	ctx := context.Background()

	// Ensure user_groups table exists (migration 00080).
	var n int
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM information_schema.tables WHERE table_schema='gratia' AND table_name='user_groups'`).Scan(&n); err != nil || n == 0 {
		t.Skip("user_groups table missing — run migration 00080")
	}

	email := "rbac-group-" + uuid.New().String()[:8] + "@test.local"
	user, err := q.CreateUser(ctx, db.CreateUserParams{
		Email:        email,
		Name:         "Group Test",
		PasswordHash: "x", // not used for login in this test
		Role:         rbac.LegacyRoleUser,
	})
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	t.Cleanup(func() {
		_ = q.DeleteUser(context.Background(), user.ID)
	})

	op, err := q.GetRoleByName(ctx, rbac.RoleOperator)
	if err != nil {
		t.Fatalf("operator role: %v", err)
	}
	if err := q.AssignUserRole(ctx, db.AssignUserRoleParams{
		UserID: user.ID,
		RoleID: op.ID,
	}); err != nil {
		t.Fatal(err)
	}

	svc := rbac.New(q)
	ok, err := svc.HasPermission(ctx, user.ID, rbac.PermUIAdminAccess)
	if err != nil || ok {
		t.Fatalf("operator-only should lack ui.admin_access: ok=%v err=%v", ok, err)
	}

	gname := "e2e-auditors-" + uuid.New().String()[:8]
	group, err := q.CreateUserGroup(ctx, db.CreateUserGroupParams{
		Name:        gname,
		Description: "integration",
	})
	if err != nil {
		t.Fatalf("create group: %v", err)
	}
	t.Cleanup(func() {
		_ = q.DeleteUserGroup(context.Background(), group.ID)
	})

	analyst, err := q.GetRoleByName(ctx, rbac.RoleAnalyst)
	if err != nil {
		t.Fatalf("analyst role: %v", err)
	}
	if err := q.AddUserGroupRole(ctx, db.AddUserGroupRoleParams{
		GroupID: group.ID,
		RoleID:  analyst.ID,
	}); err != nil {
		t.Fatal(err)
	}
	if err := q.AddUserGroupMember(ctx, db.AddUserGroupMemberParams{
		GroupID: group.ID,
		UserID:  user.ID,
	}); err != nil {
		t.Fatal(err)
	}

	svc.Invalidate(user.ID)
	ok, err = svc.HasPermission(ctx, user.ID, rbac.PermUIAdminAccess)
	if err != nil || !ok {
		t.Fatalf("after group analyst membership want ui.admin_access: ok=%v err=%v", ok, err)
	}
	ok, err = svc.HasPermission(ctx, user.ID, "agents.create")
	if err != nil || ok {
		t.Fatalf("analyst should not create agents: ok=%v err=%v", ok, err)
	}

	names, err := q.ListEffectiveRoleNames(ctx, user.ID)
	if err != nil {
		t.Fatal(err)
	}
	hasOp, hasAn := false, false
	for _, n := range names {
		if n == rbac.RoleOperator {
			hasOp = true
		}
		if n == rbac.RoleAnalyst {
			hasAn = true
		}
	}
	if !hasOp || !hasAn {
		t.Fatalf("effective roles want operator+analyst, got %v", names)
	}

	groups, err := q.ListGroupsForUser(ctx, user.ID)
	if err != nil || len(groups) != 1 || groups[0].ID != group.ID {
		t.Fatalf("ListGroupsForUser=%v err=%v", groups, err)
	}
}
