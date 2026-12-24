package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"gratia/internal/auth"
	"gratia/internal/db"
	"gratia/internal/resourceacl"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestGetAgentEffectiveAccessDB(t *testing.T) {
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

	prevPool := db.Pool
	db.Pool = pool
	t.Cleanup(func() { db.Pool = prevPool })
	resourceacl.InvalidateAllResourceACL()

	suffix := uuid.NewString()[:8]
	createUser := func(tag string) uuid.UUID {
		var id uuid.UUID
		if err := pool.QueryRow(ctx,
			`INSERT INTO gratia.users (email, name, password_hash, enabled) VALUES ($1, $2, 'x', true) RETURNING id`,
			"eff_"+tag+"_"+suffix+"@test.local", "Eff "+tag,
		).Scan(&id); err != nil {
			t.Fatalf("insert user %s: %v", tag, err)
		}
		t.Cleanup(func() { _, _ = pool.Exec(context.Background(), `DELETE FROM gratia.users WHERE id = $1`, id) })
		return id
	}

	var callerID uuid.UUID
	if err := pool.QueryRow(ctx, `SELECT id FROM gratia.users ORDER BY created_at ASC LIMIT 1`).Scan(&callerID); err != nil {
		t.Skip("no seed admin user in DB")
	}
	uAllowed := createUser("allowed")
	uDenied := createUser("denied")
	uSponsor := createUser("sponsor")

	var knID, dpReadID, dpWriteID, agentID uuid.UUID
	if err := pool.QueryRow(ctx,
		`INSERT INTO gratia.knowledge (name, slug, description, owner_user_id) VALUES ($1, $2, 'test', $3) RETURNING id`,
		"eff_kn_"+suffix, "eff-kn-"+suffix, uSponsor,
	).Scan(&knID); err != nil {
		t.Fatalf("insert knowledge: %v", err)
	}
	t.Cleanup(func() { _, _ = pool.Exec(context.Background(), `DELETE FROM gratia.knowledge WHERE id = $1`, knID) })

	if err := pool.QueryRow(ctx,
		`INSERT INTO gratia.data_products (knowledge_id, name, display_name, status, owner_user_id) VALUES ($1, $2, 'DP Read', 'production', $3) RETURNING id`,
		knID, "eff_dp_read_"+suffix, uSponsor,
	).Scan(&dpReadID); err != nil {
		t.Fatalf("insert dpRead: %v", err)
	}
	t.Cleanup(func() { _, _ = pool.Exec(context.Background(), `DELETE FROM gratia.data_products WHERE id = $1`, dpReadID) })

	if err := pool.QueryRow(ctx,
		`INSERT INTO gratia.data_products (knowledge_id, name, display_name, status, owner_user_id) VALUES ($1, $2, 'DP Write', 'production', $3) RETURNING id`,
		knID, "eff_dp_write_"+suffix, uSponsor,
	).Scan(&dpWriteID); err != nil {
		t.Fatalf("insert dpWrite: %v", err)
	}
	t.Cleanup(func() { _, _ = pool.Exec(context.Background(), `DELETE FROM gratia.data_products WHERE id = $1`, dpWriteID) })

	if err := pool.QueryRow(ctx,
		`INSERT INTO gratia.agents (name, indicator, sponsor_id, knowledge_ids, data_product_ids, enabled)
		  VALUES ($1, $2, $3, $4, $5, true) RETURNING id`,
		"eff_agent_"+suffix, "eff-agent-"+suffix, uSponsor, []uuid.UUID{knID}, []uuid.UUID{dpReadID, dpWriteID},
	).Scan(&agentID); err != nil {
		t.Fatalf("insert agent: %v", err)
	}
	t.Cleanup(func() { _, _ = pool.Exec(context.Background(), `DELETE FROM gratia.agents WHERE id = $1`, agentID) })

	// Restrict agent, knowledge, dpRead (read), dpWrite (write) to uAllowed only.
	for _, row := range []struct {
		rt    string
		rid   uuid.UUID
		level string
	}{
		{resourceacl.TypeAgent, agentID, resourceacl.LevelRead},
		{resourceacl.TypeKnowledge, knID, resourceacl.LevelRead},
		{resourceacl.TypeDataProduct, dpReadID, resourceacl.LevelRead},
		{resourceacl.TypeDataProduct, dpWriteID, resourceacl.LevelWrite},
	} {
		if _, err := pool.Exec(ctx,
			`INSERT INTO gratia.resource_acl (resource_type, resource_id, subject_type, subject_id, access_level)
			  VALUES ($1, $2, 'user', $3, $4)`,
			row.rt, row.rid, uAllowed, row.level,
		); err != nil {
			t.Fatalf("insert acl %s: %v", row.rt, err)
		}
		t.Cleanup(func(rt string, rid uuid.UUID) func() {
			return func() {
				_, _ = pool.Exec(context.Background(), `DELETE FROM gratia.resource_acl WHERE resource_type=$1 AND resource_id=$2`, rt, rid)
				resourceacl.InvalidateResourceACL(rt, rid)
			}
		}(row.rt, row.rid))
	}
	resourceacl.InvalidateAllResourceACL()

	call := func(target uuid.UUID) map[string]any {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/agents/"+agentID.String()+"/effective-access?user_id="+target.String(), nil)
		rctx := chi.NewRouteContext()
		rctx.URLParams.Add("id", agentID.String())
		req = req.WithContext(auth.ContextWithUserID(context.WithValue(req.Context(), chi.RouteCtxKey, rctx), callerID))
		rec := httptest.NewRecorder()
		GetAgentEffectiveAccess(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
		}
		var body map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("decode: %v", err)
		}
		return body
	}

	gotAllowed := call(uAllowed)
	if gotAllowed["agent_allowed"] != true {
		t.Fatalf("uAllowed agent_allowed=%v want true", gotAllowed["agent_allowed"])
	}
	kns := gotAllowed["knowledge"].([]any)
	if len(kns) != 1 || kns[0].(map[string]any)["allowed"] != true {
		t.Fatalf("uAllowed knowledge=%v", kns)
	}
	dps := gotAllowed["data_products"].([]any)
	if len(dps) != 2 {
		t.Fatalf("uAllowed data_products=%v", dps)
	}
	if dps[0].(map[string]any)["access_level"] != "read" || dps[1].(map[string]any)["access_level"] != "write" {
		t.Fatalf("uAllowed dp levels=%v", dps)
	}

	gotDenied := call(uDenied)
	if gotDenied["agent_allowed"] != false {
		t.Fatalf("uDenied agent_allowed=%v want false", gotDenied["agent_allowed"])
	}
	knsD := gotDenied["knowledge"].([]any)
	if len(knsD) != 1 || knsD[0].(map[string]any)["allowed"] != false {
		t.Fatalf("uDenied knowledge=%v", knsD)
	}
	dpsD := gotDenied["data_products"].([]any)
	if dpsD[0].(map[string]any)["access_level"] != "none" || dpsD[1].(map[string]any)["access_level"] != "none" {
		t.Fatalf("uDenied dp levels=%v", dpsD)
	}
}
