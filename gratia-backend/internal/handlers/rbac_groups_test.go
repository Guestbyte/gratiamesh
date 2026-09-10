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

func TestRBACGroupsRoundTrip(t *testing.T) {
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
		ok, _ = svc.HasPermission(ctx, root.ID, rbac.PermUsersManage)
	}
	if !ok {
		t.Skip("seed user lacks users.manage/rbac.manage")
	}

	name := "test-group-" + uuid.New().String()[:8]
	body, _ := json.Marshal(map[string]any{
		"name":        name,
		"description": "integration",
		"roleNames":   []string{"analyst"},
	})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/rbac/groups", bytes.NewReader(body))
	req = req.WithContext(auth.ContextWithUserID(ctx, root.ID))
	rec := httptest.NewRecorder()
	handlers.CreateUserGroup(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create %d %s", rec.Code, rec.Body.String())
	}
	var created map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &created)
	idStr, _ := created["id"].(string)
	groupID, err := uuid.Parse(idStr)
	if err != nil {
		t.Fatal(created)
	}
	t.Cleanup(func() {
		_ = q.DeleteUserGroup(context.Background(), groupID)
	})

	req = httptest.NewRequest(http.MethodGet, "/api/v1/rbac/groups", nil)
	req = req.WithContext(auth.ContextWithUserID(ctx, root.ID))
	rec = httptest.NewRecorder()
	handlers.ListUserGroups(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatal(rec.Body.String())
	}

	memBody, _ := json.Marshal(map[string]any{"userIds": []string{root.ID.String()}})
	req = httptest.NewRequest(http.MethodPut, "/api/v1/rbac/groups/"+groupID.String()+"/members", bytes.NewReader(memBody))
	req = req.WithContext(auth.ContextWithUserID(ctx, root.ID))
	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("id", groupID.String())
	req = req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, rctx))
	rec = httptest.NewRecorder()
	handlers.PutUserGroupMembers(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("members %d %s", rec.Code, rec.Body.String())
	}

	req = httptest.NewRequest(http.MethodGet, "/api/v1/rbac/groups/"+groupID.String()+"/members", nil)
	req = req.WithContext(auth.ContextWithUserID(ctx, root.ID))
	rctx = chi.NewRouteContext()
	rctx.URLParams.Add("id", groupID.String())
	req = req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, rctx))
	rec = httptest.NewRecorder()
	handlers.ListUserGroupMembers(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatal(rec.Body.String())
	}
	var members []map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &members)
	found := false
	for _, m := range members {
		if m["id"] == root.ID.String() {
			found = true
		}
	}
	if !found {
		t.Fatalf("root not in members: %v", members)
	}

	req = httptest.NewRequest(http.MethodDelete, "/api/v1/rbac/groups/"+groupID.String(), nil)
	req = req.WithContext(auth.ContextWithUserID(ctx, root.ID))
	rctx = chi.NewRouteContext()
	rctx.URLParams.Add("id", groupID.String())
	req = req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, rctx))
	rec = httptest.NewRecorder()
	handlers.DeleteUserGroup(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("delete %d %s", rec.Code, rec.Body.String())
	}
}
