package rbac_test

import (
	"context"
	"os"
	"testing"

	"gratia/internal/db"
	"gratia/internal/rbac"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestIntegrationRootHasSuperadminPerms(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		url = "postgres://gratiamesh:gratiamesh@localhost:5432/gratiamesh?sslmode=disable&search_path=gratia,public"
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Skipf("postgres unavailable: %v", err)
	}
	defer pool.Close()
	if err := pool.Ping(ctx); err != nil {
		t.Skipf("postgres ping: %v", err)
	}

	q := db.New(pool)
	user, err := q.GetUserByEmail(ctx, "root")
	if err != nil {
		t.Skipf("root user missing (migrations?): %v", err)
	}

	svc := rbac.New(q)
	ok, err := svc.HasPermission(ctx, user.ID, rbac.PermRBACManage)
	if err != nil {
		t.Fatal(err)
	}
	if !ok {
		t.Fatal("root should have rbac.manage (superadmin)")
	}
	ok, err = svc.HasPermission(ctx, user.ID, rbac.PermUIAdminAccess)
	if err != nil || !ok {
		t.Fatalf("root ui.admin_access: %v %v", ok, err)
	}

	codes, err := svc.ListEffective(ctx, user.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(codes) < 70 {
		t.Fatalf("superadmin expected ~75 perms, got %d", len(codes))
	}

	roles, err := q.ListUserRoles(ctx, user.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(roles) != 1 || roles[0].Name != rbac.RoleSuperadmin {
		t.Fatalf("root roles=%v", roles)
	}
}
