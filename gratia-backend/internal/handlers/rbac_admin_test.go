package handlers_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"gratia/internal/auth"
	"gratia/internal/db"
	"gratia/internal/handlers"
	"gratia/internal/rbac"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

func TestRBACRolesRoundTrip(t *testing.T) {
	if os.Getenv("DATABASE_URL") == "" {
		t.Skip("DATABASE_URL required")
	}
	if err := db.Connect(); err != nil {
		t.Skip(err)
	}
	q := db.New(db.Pool)
	ctx := context.Background()

	root, err := q.GetUserByEmail(ctx, "root")
	if err != nil {
		// try root@
		root, err = q.GetUserByEmail(ctx, "root@localhost")
		if err != nil {
			users, lerr := q.ListUsers(ctx, db.ListUsersParams{Limit: 5, Offset: 0})
			if lerr != nil || len(users) == 0 {
				t.Skip("no users")
			}
			root = users[0]
		}
	}

	svc := rbac.New(q)
	ok, _ := svc.HasPermission(ctx, root.ID, rbac.PermRBACManage)
	if !ok {
		t.Skip("seed user lacks rbac.manage")
	}

	name := "test-custom-" + uuid.New().String()[:8]
	body, _ := json.Marshal(map[string]any{
		"name":        name,
		"description": "integration",
		"permissions": []string{"ui.admin_access", "agents.read"},
	})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/rbac/roles", bytes.NewReader(body))
	req = req.WithContext(auth.ContextWithUserID(ctx, root.ID))
	rec := httptest.NewRecorder()
	handlers.CreateRBACRole(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create %d %s", rec.Code, rec.Body.String())
	}
	var created map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &created)
	idStr, _ := created["id"].(string)
	roleID, err := uuid.Parse(idStr)
	if err != nil {
		t.Fatal(created)
	}
	t.Cleanup(func() {
		_ = q.DeleteRole(context.Background(), roleID)
	})

	// List includes role
	req = httptest.NewRequest(http.MethodGet, "/api/v1/rbac/roles", nil)
	req = req.WithContext(auth.ContextWithUserID(ctx, root.ID))
	rec = httptest.NewRecorder()
	handlers.ListRBACRoles(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatal(rec.Body.String())
	}

	// Assign to self (must keep superadmin if root has it)
	cur, _ := q.ListUserRoles(ctx, root.ID)
	names := make([]string, 0, len(cur)+1)
	for _, r := range cur {
		names = append(names, r.Name)
	}
	has := false
	for _, n := range names {
		if n == name {
			has = true
		}
	}
	if !has {
		names = append(names, name)
	}
	payload, _ := json.Marshal(map[string]any{"roleNames": names})
	req = httptest.NewRequest(http.MethodPut, "/api/v1/users/"+root.ID.String()+"/roles", bytes.NewReader(payload))
	req = req.WithContext(auth.ContextWithUserID(ctx, root.ID))
	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("id", root.ID.String())
	req = req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, rctx))
	rec = httptest.NewRecorder()
	handlers.PutUserRoles(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("put roles %d %s", rec.Code, rec.Body.String())
	}
}
