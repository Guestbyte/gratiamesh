package tools

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"gratia/internal/agents"
	"gratia/internal/agents/contextpolicy"
	"gratia/internal/auth"
	"gratia/internal/dataproducts"
	"gratia/internal/db"
	"gratia/internal/resourceacl"
	"gratia/internal/storage"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

func TestSystemCatalogTools_ColumnsAndMyDocumentsArchival(t *testing.T) {
	if os.Getenv("DATABASE_URL") == "" {
		t.Skip("DATABASE_URL not set")
	}
	ctx := context.Background()
	if err := db.Connect(); err != nil {
		t.Fatalf("db.Connect: %v", err)
	}
	queries := db.New(db.Pool)

	prevStore := storage.Default()
	mem := storage.NewMapStore()
	storage.SetDefault(mem)
	t.Cleanup(func() { storage.SetDefault(prevStore) })

	suffix := uuid.NewString()[:8]
	user, err := queries.CreateUser(ctx, db.CreateUserParams{
		Email:        "autocat-" + suffix + "@test.invalid",
		Name:         "AutoCat User",
		PasswordHash: "hash",
		Role:         "user",
	})
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	agent, err := queries.CreateAgent(ctx, db.CreateAgentParams{
		Indicator:       "autocat-" + suffix,
		Name:            "Personal Test " + suffix,
		AgentType:       "leaf",
		Enabled:         true,
		ChatMemoryLimit: 20,
		ContextPolicy:   []byte(`{}`),
	})
	if err != nil {
		t.Fatalf("CreateAgent: %v", err)
	}
	sess, err := queries.CreateChatSession(ctx, db.CreateChatSessionParams{
		UserID:   user.ID,
		AgentID:  uuid.NullUUID{UUID: agent.ID, Valid: true},
		Title:    pgtype.Text{String: "Docs", Valid: true},
		Metadata: []byte(`{}`),
	})
	if err != nil {
		t.Fatalf("CreateChatSession: %v", err)
	}
	attKey := storage.Key(storage.PrefixChat, sess.ID.String(), "factura_taller.jpg")
	if err := mem.Put(ctx, attKey, "image/jpeg", []byte("fake-jpeg-bytes")); err != nil {
		t.Fatalf("mem.Put: %v", err)
	}
	att, err := queries.CreateChatAttachment(ctx, db.CreateChatAttachmentParams{
		ID:          uuid.New(),
		SessionID:   sess.ID,
		UserID:      user.ID,
		FileName:    "factura_taller.jpg",
		ContentType: "image/jpeg",
		FileSize:    15,
		StorageKey:  attKey,
	})
	if err != nil {
		t.Fatalf("CreateChatAttachment: %v", err)
	}

	userCtx := auth.ContextWithUserID(ctx, user.ID)
	userCtx = agents.WithToolInvocationScope(userCtx, agents.ToolInvocationScope{
		SessionID: sess.ID,
		AgentID:   agent.ID,
	})

	deps := CatalogToolDeps{
		Queries:              queries,
		AgentID:              agent.ID,
		AgentName:            agent.Name,
		CatalogManageEnabled: true,
		AutonomousCatalog: &contextpolicy.AutonomousCatalog{
			MaxDataProducts: 25,
			MaxColumns:      30,
		},
		State: NewCatalogRuntimeState(nil, nil),
	}

	// 1. create_data_product creates table, certifies, grants write ACL to user, binds agent.
	createTool, ok := CatalogManageToolByName("create_data_product", deps)
	if !ok {
		t.Fatal("create_data_product not found")
	}
	rawCreate, err := createTool.Run(userCtx, json.RawMessage(`{
		"name": "mantenimiento_coche_` + suffix + `",
		"display_name": "Mantenimiento del coche",
		"description": "Partes de taller",
		"columns": [
			{"name": "fecha", "type": "date", "required": true},
			{"name": "km_texto", "type": "text"},
			{"name": "importe", "type": "number"},
			{"name": "notas", "type": "text"}
		],
		"natural_key": ["fecha"]
	}`))
	if err != nil {
		t.Fatalf("create_data_product: %v", err)
	}
	var created map[string]any
	if err := json.Unmarshal([]byte(rawCreate), &created); err != nil {
		t.Fatalf("unmarshal create: %v", err)
	}
	dpName := created["name"].(string)
	dpID := uuid.MustParse(created["id"].(string))

	// 2. extend_data_product adds a column.
	extTool, _ := CatalogManageToolByName("extend_data_product", deps)
	if _, err := extTool.Run(userCtx, json.RawMessage(`{"data_product":"` + dpName + `","add_columns":[{"name":"taller","type":"text"}]}`)); err != nil {
		t.Fatalf("extend_data_product: %v", err)
	}

	// 3. upsert_record archives attachment to My Documents (userdocs/) and links document_id without duplicating.
	var upsertTool agents.Tool
	for _, rt := range RecordTools(deps) {
		if rt.Name == "upsert_record" {
			upsertTool = rt
		}
	}
	upArgs := json.RawMessage(`{
		"data_product": "` + dpName + `",
		"values": {"fecha": "2026-12-29", "km_texto": "45000", "importe": 180.5, "notas": "revision", "taller": "Auto Sur"},
		"attachment_id": "` + att.ID.String() + `"
	}`)
	rawUp1, err := upsertTool.Run(userCtx, upArgs)
	if err != nil {
		t.Fatalf("upsert_record 1: %v", err)
	}
	var up1 map[string]any
	_ = json.Unmarshal([]byte(rawUp1), &up1)
	docID1, _ := up1["archived_document_id"].(string)
	if docID1 == "" {
		t.Fatalf("expected archived_document_id, got %v", up1)
	}
	if prevURL, _ := up1["preview_url"].(string); !strings.HasPrefix(prevURL, "/api/v1/chat/my-documents/") {
		t.Fatalf("expected My Documents preview_url, got %q", prevURL)
	}
	if dlURL, _ := up1["download_url"].(string); !strings.HasSuffix(dlURL, "/file?download=1") {
		t.Fatalf("expected My Documents download_url, got %q", dlURL)
	}
	if sk, _ := up1["archived_storage_key"].(string); !strings.HasPrefix(sk, "userdocs/") {
		t.Fatalf("expected userdocs/ storage key, got %q", sk)
	}

	// Deduplication: second upsert with same attachment_id reuses the same My Documents entry.
	rawUp2, err := upsertTool.Run(userCtx, upArgs)
	if err != nil {
		t.Fatalf("upsert_record 2: %v", err)
	}
	var up2 map[string]any
	_ = json.Unmarshal([]byte(rawUp2), &up2)
	if up2["archived_document_id"] != docID1 {
		t.Fatalf("expected dedup doc %s, got %v", docID1, up2["archived_document_id"])
	}

	// 4. alter_data_product_column: rename km_texto -> km and losslessly convert text ("45000") -> integer.
	alterTool, _ := CatalogManageToolByName("alter_data_product_column", deps)
	if _, err := alterTool.Run(userCtx, json.RawMessage(`{"data_product":"` + dpName + `","column":"km_texto","new_name":"km","new_type":"integer"}`)); err != nil {
		t.Fatalf("alter_data_product_column lossless: %v", err)
	}
	// Lossy conversion ("revision" -> integer) MUST be rejected.
	if _, err := alterTool.Run(userCtx, json.RawMessage(`{"data_product":"` + dpName + `","column":"notas","new_type":"integer"}`)); err == nil {
		t.Fatalf("expected lossy type conversion text('revision')->integer to fail")
	}

	// 5. delete_data_product_column removes column from schema and physical table.
	delColTool, _ := CatalogManageToolByName("delete_data_product_column", deps)
	if _, err := delColTool.Run(userCtx, json.RawMessage(`{"data_product":"` + dpName + `","column":"notas"}`)); err != nil {
		t.Fatalf("delete_data_product_column: %v", err)
	}
	dpAfter, err := queries.GetDataProductByID(ctx, dpID)
	if err != nil {
		t.Fatalf("GetDataProductByID: %v", err)
	}
	schemaAfter, err := dataproducts.ParseAttributeSchema(dpAfter.AttributeSchema)
	if err != nil {
		t.Fatalf("ParseAttributeSchema: %v", err)
	}
	hasKM, hasNotas := false, false
	for _, f := range schemaAfter.Fields {
		if f.Name == "km" && f.Type == "int" {
			hasKM = true
		}
		if f.Name == "notas" {
			hasNotas = true
		}
	}
	if !hasKM || hasNotas {
		t.Fatalf("unexpected schema after alter+delete: %+v", schemaAfter.Fields)
	}

	// 6. Non-agent DP with user write ACL can also be extended.
	manualSchemaObj := dataproducts.AttributeSchema{
		Fields: []dataproducts.AttributeField{{Name: "concepto", Type: "text"}},
	}
	manualSchema, _ := dataproducts.MarshalAttributeSchema(manualSchemaObj)
	manualDP, err := queries.InsertDataProduct(ctx, db.InsertDataProductParams{
		Name:         "manual_dp_" + suffix,
		DisplayName:  "Manual DP",
		Version:      "1.0.0",
		Status:       "draft",
		Kind:         "tabular",
		SourceType:   "knowledge",
		SourceConfig: []byte(`{}`),
		QualityRules: []byte("[]"),
	})
	if err != nil {
		t.Fatalf("InsertDataProduct manual: %v", err)
	}
	_, _ = queries.UpdateDataProductAttributeSchema(ctx, db.UpdateDataProductAttributeSchemaParams{
		ID:              manualDP.ID,
		AttributeSchema: manualSchema,
		RecordsEnabled:  pgtype.Bool{Bool: true, Valid: true},
	})
	mRel := dataproducts.SanitizeRelationName(manualDP.Name)
	_ = dataproducts.CreateRecordsTable(ctx, db.Pool, mRel, manualSchemaObj)
	_, _ = queries.UpdateDataProductRecordsRelation(ctx, db.UpdateDataProductRecordsRelationParams{
		ID:              manualDP.ID,
		RecordsRelation: pgtype.Text{String: "gratia_records." + mRel, Valid: true},
		Status:          pgtype.Text{String: "production", Valid: true},
	})
	_ = queries.InsertResourceACL(ctx, db.InsertResourceACLParams{
		ResourceType: resourceacl.TypeDataProduct,
		ResourceID:   manualDP.ID,
		SubjectType:  "user",
		SubjectID:    user.ID,
		AccessLevel:  resourceacl.LevelWrite,
	})
	resourceacl.InvalidateResourceACL(resourceacl.TypeDataProduct, manualDP.ID)
	if _, err := extTool.Run(userCtx, json.RawMessage(`{"data_product":"` + manualDP.ID.String() + `","add_columns":[{"name":"importe","type":"number"}]}`)); err != nil {
		t.Fatalf("expected extend_data_product to work on non-agent DP with write ACL: %v", err)
	}
}
