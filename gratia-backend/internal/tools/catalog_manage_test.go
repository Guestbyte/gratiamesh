package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"

	"gratia/internal/agents"
	"gratia/internal/agents/contextpolicy"
	"gratia/internal/auth"
	"gratia/internal/db"
	"gratia/internal/storage"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestAutonomousCatalogTools_DisabledByDefault(t *testing.T) {
	if got := AutonomousCatalogTools(CatalogToolDeps{}); got != nil {
		t.Fatalf("expected nil when AutonomousCatalog is nil, got %v", toolNames(got))
	}
	if got := AutonomousCatalogTools(CatalogToolDeps{
		AutonomousCatalog: &contextpolicy.AutonomousCatalog{Enabled: false},
	}); got != nil {
		t.Fatalf("expected nil when Enabled=false, got %v", toolNames(got))
	}
	got := AutonomousCatalogTools(CatalogToolDeps{
		AutonomousCatalog: &contextpolicy.AutonomousCatalog{Enabled: true},
	})
	if len(got) != 2 || got[0].Name != "create_data_product" || got[1].Name != "extend_data_product" {
		t.Fatalf("unexpected tools: %v", toolNames(got))
	}
}

func TestAutonomousCatalog_CreateExtendAndArchiveAttachmentDB(t *testing.T) {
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

	prevStore := storage.Default()
	memStore := storage.NewMapStore()
	storage.SetDefault(memStore)
	t.Cleanup(func() { storage.SetDefault(prevStore) })

	q := db.New(pool)
	suffix := uuid.NewString()[:8]

	// Create user, agent, archive knowledge collection, chat session, and attachment.
	userID := uuid.New()
	if _, err := pool.Exec(ctx,
		"INSERT INTO gratia.users (id, name, email, password_hash, role) VALUES ($1, 'Auto Test', $2, 'x', 'user')",
		userID, "auto-"+suffix+"@example.com",
	); err != nil {
		t.Fatalf("insert user: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), "DELETE FROM gratia.users WHERE id = $1", userID)
	})

	agentID := uuid.New()
	if _, err := pool.Exec(ctx,
		"INSERT INTO gratia.agents (id, indicator, name, agent_type, enabled, sponsor_id) VALUES ($1, $2, $3, 'leaf', true, $4)",
		agentID, "auto_"+suffix, "Personal Test", userID,
	); err != nil {
		t.Fatalf("insert agent: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), "DELETE FROM gratia.agents WHERE id = $1", agentID)
	})

	kbID := uuid.New()
	if _, err := pool.Exec(ctx,
		"INSERT INTO gratia.knowledge (id, name, slug, source_type, owner_user_id) VALUES ($1, $2, $3, 'files', $4)",
		kbID, "Personal Originals "+suffix, "personal-originals-"+suffix, userID,
	); err != nil {
		t.Fatalf("insert knowledge: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), "DELETE FROM gratia.background_jobs WHERE EXISTS (SELECT 1 FROM gratia.knowledge_documents d WHERE d.knowledge_id = $1 AND payload::text LIKE '%' || d.id::text || '%')", kbID)
		_, _ = pool.Exec(context.Background(), "DELETE FROM gratia.knowledge_documents WHERE knowledge_id = $1", kbID)
		_, _ = pool.Exec(context.Background(), "DELETE FROM gratia.knowledge WHERE id = $1", kbID)
	})

	sessionID := uuid.New()
	if _, err := pool.Exec(ctx,
		"INSERT INTO gratia.chat_sessions (id, agent_id, user_id, title) VALUES ($1, $2, $3, 'test')",
		sessionID, agentID, userID,
	); err != nil {
		t.Fatalf("insert chat session: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), "DELETE FROM gratia.chat_sessions WHERE id = $1", sessionID)
	})

	attID := uuid.New()
	attKey := storage.Key(storage.PrefixChat, sessionID.String()+"/"+attID.String(), "taller.jpg")
	if err := memStore.Put(ctx, attKey, "image/jpeg", []byte{0xff, 0xd8, 0xff, 0xe0}); err != nil {
		t.Fatal(err)
	}
	if _, err := q.CreateChatAttachment(ctx, db.CreateChatAttachmentParams{
		ID:          attID,
		SessionID:   sessionID,
		UserID:      userID,
		FileName:    "taller.jpg",
		ContentType: "image/jpeg",
		FileSize:    4,
		StorageKey:  attKey,
	}); err != nil {
		t.Fatalf("create chat attachment: %v", err)
	}

	deps := CatalogToolDeps{
		Queries:            q,
		AgentID:            agentID,
		AgentName:          "Personal Test",
		PIIPolicy:          "allow",
		ArchiveKnowledgeID: kbID,
		AutonomousCatalog: &contextpolicy.AutonomousCatalog{
			Enabled:         true,
			MaxDataProducts: 1,
			MaxColumns:      10,
		},
		State: NewCatalogRuntimeState(nil, nil),
	}

	runCtx := auth.ContextWithUserID(ctx, userID)
	runCtx = agents.WithToolInvocationScope(runCtx, agents.ToolInvocationScope{
		AgentID:   agentID,
		SessionID: sessionID,
	})

	manageTools := AutonomousCatalogTools(deps)
	catTools := CatalogTools(deps)
	recTools := RecordTools(deps)

	// 1. Create tabular DP autonomously.
	dpName := "car_maint_" + suffix
	createArgs, _ := json.Marshal(map[string]any{
		"name":         dpName,
		"display_name": "Mantenimiento coche",
		"description":  "Partes de mantenimiento del coche",
		"columns": []map[string]any{
			{"name": "fecha", "type": "date", "required": true},
			{"name": "taller", "type": "text"},
			{"name": "importe", "type": "number"},
		},
		"natural_key": []string{"fecha", "taller"},
	})
	createOut, err := toolByName(t, manageTools, "create_data_product").Run(runCtx, createArgs)
	if err != nil {
		t.Fatalf("create_data_product failed: %v", err)
	}
	var created struct {
		ID             string `json:"id"`
		Name           string `json:"name"`
		CreatedByAgent bool   `json:"created_by_agent"`
	}
	if err := json.Unmarshal([]byte(createOut), &created); err != nil || !created.CreatedByAgent {
		t.Fatalf("unexpected create output: %s", createOut)
	}
	dpUUID := uuid.MustParse(created.ID)
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), fmt.Sprintf("DROP TABLE IF EXISTS gratia_records.%q", "dp_"+created.Name))
		_, _ = pool.Exec(context.Background(), "DELETE FROM gratia.resource_acl WHERE resource_id = $1", dpUUID)
		_, _ = pool.Exec(context.Background(), "DELETE FROM gratia.data_products WHERE id = $1", dpUUID)
	})

	// 2. list_certified_objects immediately sees the new DP in the same turn.
	listOut, err := toolByName(t, catTools, "list_certified_objects").Run(runCtx, json.RawMessage("{}"))
	if err != nil {
		t.Fatalf("list_certified_objects: %v", err)
	}
	if !strings.Contains(listOut, created.Name) || !strings.Contains(listOut, `"created_by_agent":true`) {
		t.Fatalf("list_certified_objects missing new DP: %s", listOut)
	}

	// 3. MaxDataProducts=1 blocks creating a second DP.
	secondArgs, _ := json.Marshal(map[string]any{
		"name":        "facturas_" + suffix,
		"description": "Facturas",
		"columns":     []map[string]any{{"name": "total", "type": "number"}},
	})
	if _, err := toolByName(t, manageTools, "create_data_product").Run(runCtx, secondArgs); err == nil || !strings.Contains(err.Error(), "limit reached") {
		t.Fatalf("expected limit reached error, got %v", err)
	}

	// 4. Extend DP with a new column.
	extArgs, _ := json.Marshal(map[string]any{
		"data_product": created.Name,
		"add_columns":  []map[string]any{{"name": "km", "type": "integer"}},
	})
	extOut, err := toolByName(t, manageTools, "extend_data_product").Run(runCtx, extArgs)
	if err != nil || !strings.Contains(extOut, `"km"`) {
		t.Fatalf("extend_data_product failed: out=%s err=%v", extOut, err)
	}

	// 5. upsert_record archives the chat attachment durably in S3 and links document_id.
	upsertArgs, _ := json.Marshal(map[string]any{
		"data_product":  created.Name,
		"attachment_id": attID.String(),
		"values": map[string]any{
			"fecha":   "2026-12-29",
			"taller":  "Taller Norte",
			"importe": 245.5,
			"km":      84200,
		},
	})
	upOut, err := toolByName(t, recTools, "upsert_record").Run(runCtx, upsertArgs)
	if err != nil {
		t.Fatalf("upsert_record failed: %v", err)
	}
	var upRow map[string]any
	if err := json.Unmarshal([]byte(upOut), &upRow); err != nil {
		t.Fatalf("decode upsert output: %v", err)
	}
	docID1, _ := upRow["archived_document_id"].(string)
	storageKey1, _ := upRow["archived_storage_key"].(string)
	if docID1 == "" || !strings.HasPrefix(storageKey1, "knowledge/") {
		t.Fatalf("expected archived knowledge document, got %v", upRow)
	}
	if _, _, err := memStore.Get(ctx, storageKey1); err != nil {
		t.Fatalf("archived object missing in S3: %v", err)
	}

	// 6. Second upsert with the same attachment_id reuses the archived document (no S3 duplication).
	upsertArgs2, _ := json.Marshal(map[string]any{
		"data_product":  created.Name,
		"attachment_id": attID.String(),
		"values": map[string]any{
			"fecha":   "2026-12-30",
			"taller":  "Taller Sur",
			"importe": 90.0,
			"km":      84300,
		},
	})
	upOut2, err := toolByName(t, recTools, "upsert_record").Run(runCtx, upsertArgs2)
	if err != nil {
		t.Fatalf("second upsert_record failed: %v", err)
	}
	var upRow2 map[string]any
	_ = json.Unmarshal([]byte(upOut2), &upRow2)
	if upRow2["archived_document_id"] != docID1 {
		t.Fatalf("expected attachment deduplication to reuse doc %s, got %v", docID1, upRow2["archived_document_id"])
	}
}
