package platform

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"gratia/internal/auth"
	"gratia/internal/db"
	"gratia/internal/platformassist"
	"gratia/internal/toolgroups"

	"github.com/jackc/pgx/v5/pgxpool"
)

func settingsTestPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		url = "postgres://gratiamesh:gratiamesh@localhost:5432/gratiamesh?sslmode=disable&search_path=gratia,public"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Skipf("postgres unavailable: %v", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		t.Skipf("postgres unavailable: %v", err)
	}
	t.Cleanup(func() { pool.Close() })
	return pool
}

func adminCtx(t *testing.T, queries *db.Queries) context.Context {
	t.Helper()
	user, err := queries.GetUserByEmail(context.Background(), "root")
	if err != nil {
		t.Fatalf("root user: %v", err)
	}
	if user.Role != "admin" {
		t.Fatalf("root role=%q", user.Role)
	}
	return auth.ContextWithUserID(context.Background(), user.ID)
}

func TestEnsureBindsAppSettingsToolsToAssistant(t *testing.T) {
	pool := settingsTestPool(t)
	queries := db.New(pool)
	ctx := context.Background()

	if err := platformassist.Ensure(ctx, queries); err != nil {
		t.Fatalf("Ensure: %v", err)
	}

	getTool, err := queries.GetToolByName(ctx, "gm_get_app_settings")
	if err != nil {
		t.Fatalf("gm_get_app_settings missing after Ensure: %v", err)
	}
	updateTool, err := queries.GetToolByName(ctx, "gm_update_app_settings")
	if err != nil {
		t.Fatalf("gm_update_app_settings missing after Ensure: %v", err)
	}
	if getTool.GroupID != toolgroups.PlatformReadID {
		t.Fatalf("gm_get_app_settings group=%s want read", getTool.GroupID)
	}
	if updateTool.GroupID != toolgroups.PlatformWriteID {
		t.Fatalf("gm_update_app_settings group=%s want write", updateTool.GroupID)
	}

	agent, err := queries.GetAgentByIndicator(ctx, platformassist.Indicator)
	if err != nil {
		t.Fatalf("assistant missing: %v", err)
	}
	groups, err := queries.ListAgentToolGroups(ctx, agent.ID)
	if err != nil {
		t.Fatalf("list agent tool groups: %v", err)
	}
	haveRead, haveWrite := false, false
	for _, g := range groups {
		switch g.Slug {
		case "gratia-platform-read":
			haveRead = true
		case "gratia-platform-write":
			haveWrite = true
		}
	}
	if !haveRead || !haveWrite {
		t.Fatalf("assistant groups: read=%v write=%v", haveRead, haveWrite)
	}

	effective, err := queries.ListEffectiveToolsForAgent(ctx, agent.ID)
	if err != nil {
		t.Fatalf("ListEffectiveToolsForAgent: %v", err)
	}
	seen := map[string]bool{}
	for _, tool := range effective {
		seen[tool.Name] = true
	}
	if !seen["gm_get_app_settings"] || !seen["gm_update_app_settings"] {
		t.Fatalf("settings tools not effective for assistant; seen get=%v update=%v (n=%d)",
			seen["gm_get_app_settings"], seen["gm_update_app_settings"], len(effective))
	}
}

func TestAppSettingsGetUpdateRoundTrip(t *testing.T) {
	pool := settingsTestPool(t)
	queries := db.New(pool)
	ctx := adminCtx(t, queries)

	if err := platformassist.Ensure(ctx, queries); err != nil {
		t.Fatalf("Ensure: %v", err)
	}

	beforeRaw, err := actionGetAppSettings(ctx, queries, nil)
	if err != nil {
		t.Fatalf("settings.get: %v", err)
	}
	var before map[string]any
	if err := json.Unmarshal([]byte(beforeRaw), &before); err != nil {
		t.Fatalf("decode get: %v", err)
	}
	origName, _ := before["app_display_name"].(string)
	if origName == "" {
		t.Fatal("empty app_display_name")
	}

	marker := "GM-Settings-Test-" + time.Now().UTC().Format("150405")
	patch, _ := json.Marshal(map[string]any{
		"confirm":          true,
		"app_display_name": marker,
		"default_user_token_quota": map[string]any{
			"limit_tokens": 123456,
			"period":       "day",
			"timezone":     "UTC",
		},
	})
	updatedRaw, err := actionUpdateAppSettings(ctx, queries, patch)
	if err != nil {
		t.Fatalf("settings.update: %v", err)
	}
	t.Cleanup(func() {
		restore := map[string]any{
			"confirm":                  true,
			"app_display_name":         origName,
			"default_user_token_quota": before["default_user_token_quota"],
		}
		body, _ := json.Marshal(restore)
		_, _ = actionUpdateAppSettings(ctx, queries, body)
	})

	var updated map[string]any
	if err := json.Unmarshal([]byte(updatedRaw), &updated); err != nil {
		t.Fatalf("decode update: %v", err)
	}
	if updated["app_display_name"] != marker {
		t.Fatalf("display name=%v want %q", updated["app_display_name"], marker)
	}
	quota, _ := updated["default_user_token_quota"].(map[string]any)
	if quota == nil {
		t.Fatal("missing default_user_token_quota after update")
	}
	if int(quota["limit_tokens"].(float64)) != 123456 {
		t.Fatalf("limit_tokens=%v", quota["limit_tokens"])
	}

	if _, err := actionUpdateAppSettings(ctx, queries, json.RawMessage(`{"app_display_name":"nope"}`)); err == nil {
		t.Fatal("expected confirm error")
	} else if !strings.Contains(err.Error(), "confirm=true") {
		t.Fatalf("unexpected err: %v", err)
	}
}
