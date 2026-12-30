package server

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"gratia/internal/agentrun"
	"gratia/internal/agents"
	"gratia/internal/auth"
	"gratia/internal/dataproducts"
	"gratia/internal/db"
	"gratia/internal/embedding"
	"gratia/internal/rbac"
	"gratia/internal/repository/vectorrepo"
	"gratia/internal/resourceacl"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pgvector/pgvector-go"
)

func TestHybridDataProductSearch(t *testing.T) {
	srv, tokenSvc := setupE2EServer(t)
	h := srv.Router()
	ctx := context.Background()
	q := db.New(db.Pool)
	suffix := strings.ReplaceAll(uuid.NewString()[:8], "-", "")

	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := db.Pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	insert := func(sql string, args ...any) uuid.UUID {
		t.Helper()
		var id uuid.UUID
		if err := db.Pool.QueryRow(ctx, sql, args...).Scan(&id); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
		return id
	}
	cleanup := func(sql string, args ...any) {
		t.Cleanup(func() { _, _ = db.Pool.Exec(context.Background(), sql, args...) })
	}

	emb := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Model string `json:"model"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		v := []float32{1, 0, 0}
		if strings.Contains(req.Model, "hybrid-second") {
			v = []float32{1, 0}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"data": []any{map[string]any{"embedding": v, "index": 0}}})
	}))
	t.Cleanup(emb.Close)
	t.Setenv("BIFROST_BASE_URL", emb.URL)

	user := func(tag string, perms ...string) (uuid.UUID, string) {
		email := tag + "-" + suffix + "@hybrid.test"
		id := insert("INSERT INTO gratia.users (email, name, password_hash, role, enabled) VALUES ($1, $2, 'x', 'user', true) RETURNING id", email, tag)
		cleanup("DELETE FROM gratia.users WHERE id=$1", id)
		role := insert("INSERT INTO gratia.roles (name, description) VALUES ($1, 'hybrid test') RETURNING id", "hybrid_"+tag+"_"+suffix)
		cleanup("DELETE FROM gratia.roles WHERE id=$1", role)
		for _, p := range perms {
			exec("INSERT INTO gratia.role_permissions (role_id, permission_id) SELECT $1, id FROM gratia.permissions WHERE code=$2 ON CONFLICT DO NOTHING", role, p)
		}
		exec("INSERT INTO gratia.user_roles (user_id, role_id) VALUES ($1,$2)", id, role)
		tok, err := tokenSvc.GenerateToken(id, email, "user", time.Hour)
		if err != nil {
			t.Fatal(err)
		}
		return id, tok
	}
	admin, adminJWT := user("admin", "rbac.manage", "data_products.records_read", "data_products.records_write", "knowledge.read")
	reader, readerJWT := user("reader", "data_products.records_read", "knowledge.read", "glossary.read")
	rbac.Shared(q).InvalidateAll()

	model := func(name string) (uuid.UUID, string) {
		id := insert(`INSERT INTO gratia.llms (name, provider, model_name, enabled, extra) VALUES ($1, 'openai', $2, true, '{"gm":{"type":"embeddings"}}') RETURNING id`, name+"-"+suffix, name)
		cleanup("DELETE FROM gratia.llms WHERE id=$1", id)
		llm, err := q.GetLLMByID(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		return id, embedding.StorageKey(ctx, q, llm)
	}
	m1, key1 := model("hybrid-first")
	m2, key2 := model("hybrid-second")

	vec := vectorrepo.NewVectorRepo(db.Pool)
	group := insert("INSERT INTO gratia.user_groups (name) VALUES ($1) RETURNING id", "hybrid-group-"+suffix)
	cleanup("DELETE FROM gratia.user_groups WHERE id=$1", group)
	otherGroup := insert("INSERT INTO gratia.user_groups (name) VALUES ($1) RETURNING id", "hybrid-other-"+suffix)
	cleanup("DELETE FROM gratia.user_groups WHERE id=$1", otherGroup)

	var ord int32
	addDoc := func(kid uuid.UUID, text string, m uuid.UUID, allowed ...uuid.UUID) {
		if allowed == nil {
			allowed = []uuid.UUID{}
		}
		doc := insert("INSERT INTO gratia.knowledge_documents (knowledge_id, file_name, source_uri, status, allowed_groups) VALUES ($1,$2,$3,'ready',$4) RETURNING id",
			kid, text+".txt", "file:///"+text, allowed)
		ord++
		ch, err := q.CreateChunk(ctx, db.CreateChunkParams{KnowledgeID: kid, DocumentID: uuid.NullUUID{UUID: doc, Valid: true}, Ord: ord, Content: "cancellation policy " + text})
		if err != nil {
			t.Fatal(err)
		}
		key, v := key1, []float32{1, 0, 0}
		if m == m2 {
			key, v = key2, []float32{1, 0}
		}
		if err := vec.BulkUpsertEmbeddings(ctx, kid, []uuid.UUID{ch.ID}, key, []pgvector.Vector{pgvector.NewVector(v)}); err != nil {
			t.Fatal(err)
		}
	}
	knowledge := func(name string, m uuid.UUID, owner uuid.UUID) uuid.UUID {
		n := name + "-" + suffix
		id := insert("INSERT INTO gratia.knowledge (name, slug, source_type, status, embedding_llm_id, owner_user_id) VALUES ($1,$1,'files','ready',$2,$3) RETURNING id", n, m, owner)
		cleanup("DELETE FROM gratia.knowledge WHERE id=$1", id)
		cleanup("DELETE FROM gratia.resource_acl WHERE resource_id=$1", id)
		return id
	}
	exec("INSERT INTO gratia.llm_providers (name, kind, enabled) VALUES ('openai', 'openai', true) ON CONFLICT (name) DO UPDATE SET enabled = true")
	k1 := knowledge("linked-first", m1, admin)
	k2 := knowledge("linked-second", m2, admin)
	kPrivate := knowledge("private-collection", m1, admin)
	kUnlinked := knowledge("unlinked-collection", m1, admin)
	addDoc(k1, "publicdoc", m1)
	addDoc(k1, "groupdoc", m1, group)
	addDoc(k1, "secretdoc", m1, otherGroup)
	addDoc(k2, "secondmodeldoc", m2)
	addDoc(kPrivate, "privatedoc", m1)
	addDoc(kUnlinked, "unlinkeddoc", m1)
	exec("INSERT INTO gratia.resource_acl (resource_type, resource_id, subject_type, subject_id, access_level) VALUES ('knowledge',$1,'user',$2,'read')", kPrivate, admin)
	exec("INSERT INTO gratia.resource_acl (resource_type, resource_id, subject_type, subject_id, access_level) VALUES ('knowledge',$1,'user',$2,'read')", k1, reader)
	exec("INSERT INTO gratia.resource_acl (resource_type, resource_id, subject_type, subject_id, access_level) VALUES ('knowledge',$1,'user',$2,'read')", k2, reader)

	// Separate database so the SQL Data Product is an external datasource.
	extName := "hybrid_ext_" + suffix
	exec("CREATE DATABASE " + extName)
	cfg, err := pgxpool.ParseConfig(os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConnConfig.Database = extName
	ext, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ext.Close()
		_, _ = db.Pool.Exec(context.Background(), "DROP DATABASE IF EXISTS "+extName+" WITH (FORCE)")
	})
	if _, err := ext.Exec(ctx, `CREATE TABLE public.policies (region text, email text);
		INSERT INTO public.policies VALUES ('ES','ana@acme.com'),('US','bob@acme.com')`); err != nil {
		t.Fatal(err)
	}
	// Datasources block loopback addresses; expose the test database through a private interface.
	var proxyHost string
	addrs, _ := net.InterfaceAddrs()
	for _, a := range addrs {
		if n, ok := a.(*net.IPNet); ok && n.IP.To4() != nil && n.IP.IsPrivate() {
			proxyHost = n.IP.String()
			break
		}
	}
	if proxyHost == "" {
		t.Skip("no private network interface for SQL datasource test")
	}
	ln, err := net.Listen("tcp", net.JoinHostPort(proxyHost, "0"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	target := net.JoinHostPort(cfg.ConnConfig.Host, fmt.Sprint(cfg.ConnConfig.Port))
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				defer c.Close()
				up, err := net.Dial("tcp", target)
				if err != nil {
					return
				}
				defer up.Close()
				go func() { _, _ = io.Copy(up, c) }()
				_, _ = io.Copy(c, up)
			}()
		}
	}()
	proxyPort := ln.Addr().(*net.TCPAddr).Port
	t.Setenv("GRATIA_DATASOURCE_ALLOWED_PRIVATE_HOSTS", fmt.Sprintf("%s:%d", proxyHost, proxyPort))
	dsCfg, _ := json.Marshal(map[string]any{
		"host": proxyHost, "port": proxyPort, "database": extName,
		"user": cfg.ConnConfig.User, "password": cfg.ConnConfig.Password, "sslmode": "disable",
		"sql_access": map[string]any{"enabled": true, "allowed_schemas": []string{"public"}},
	})
	ds := insert("INSERT INTO gratia.datasources (name, slug, kind, config) VALUES ($1,$1,'postgres',$2) RETURNING id", "hybrid-ds-"+suffix, dsCfg)
	cleanup("DELETE FROM gratia.datasources WHERE id=$1", ds)

	schema := dataproducts.AttributeSchema{Version: 1, Fields: []dataproducts.AttributeField{
		{Name: "region", Type: "text"},
		{Name: "email", Type: "text", PIIHandling: "mask"},
	}}
	schemaRaw, _ := dataproducts.MarshalAttributeSchema(schema)
	src, _ := json.Marshal(dataproducts.SQLSourceConfig{DatasourceID: ds.String(), Schema: "public", Relation: "policies", RelationKind: "table"})
	dpID := insert(`INSERT INTO gratia.data_products (name, display_name, status, owner_user_id, attribute_schema, source_type, source_config, consumption_policy, validation_status)
		VALUES ($1,$1,'production',$2,$3,'sql_query',$4,'warn','passed') RETURNING id`, "hybrid_"+suffix, admin, schemaRaw, src)
	cleanup("DELETE FROM gratia.data_products WHERE id=$1", dpID)
	cleanup("DELETE FROM gratia.audit_events WHERE resource_id=$1", dpID.String())
	for _, k := range []uuid.UUID{k1, k2, kPrivate} {
		exec("INSERT INTO gratia.knowledge_data_products (knowledge_id, data_product_id) VALUES ($1,$2)", k, dpID)
	}
	exec("INSERT INTO gratia.data_product_row_rules (data_product_id, subject_type, subject_id, column_name, operator, value) VALUES ($1,'user',$2,'region','eq','ES')", dpID, reader)
	exec("INSERT INTO gratia.resource_acl (resource_type, resource_id, subject_type, subject_id, access_level) VALUES ('data_product',$1,'user',$2,'read')", dpID, reader)
	resourceacl.InvalidateAllResourceACL()

	loadDP := func() db.GratiaDataProduct {
		dp, err := q.GetDataProductByID(ctx, dpID)
		if err != nil {
			t.Fatal(err)
		}
		return dp
	}
	readerCtx := auth.ContextWithUserID(ctx, reader)
	contains := func(t *testing.T, got string, want []string, deny []string) {
		t.Helper()
		for _, w := range want {
			if !strings.Contains(got, w) {
				t.Errorf("missing %q in %s", w, got)
			}
		}
		for _, d := range deny {
			if strings.Contains(got, d) {
				t.Errorf("unexpected %q in %s", d, got)
			}
		}
	}
	js := func(v any) string { b, _ := json.Marshal(v); return string(b) }
	search := func(c context.Context, k int) string {
		t.Helper()
		res, err := dataproducts.SearchDPKnowledge(c, q, loadDP(), "cancellation policy", k)
		if err != nil {
			t.Fatal(err)
		}
		return js(res)
	}

	t.Run("ScopingAndDocumentACL", func(t *testing.T) {
		got := search(readerCtx, 20)
		contains(t, got, []string{"publicdoc", "secondmodeldoc", "file:///publicdoc"}, []string{"groupdoc", "secretdoc", "privatedoc", "unlinkeddoc", "private-collection"})
		contains(t, search(auth.ContextWithUserID(ctx, admin), 20), []string{"publicdoc", "groupdoc", "secretdoc", "privatedoc"}, []string{"unlinkeddoc"})

		exec("INSERT INTO gratia.user_group_members (group_id, user_id) VALUES ($1,$2)", group, reader)
		contains(t, search(readerCtx, 20), []string{"publicdoc", "groupdoc"}, []string{"secretdoc"})

		// Owning one collection must not bypass document ACLs in another.
		exec("UPDATE gratia.knowledge SET owner_user_id=$2 WHERE id=$1", k2, reader)
		addDoc(k2, "owneddoc", m2, otherGroup)
		contains(t, search(readerCtx, 20), []string{"owneddoc", "publicdoc"}, []string{"secretdoc"})
		exec("UPDATE gratia.knowledge SET owner_user_id=$2 WHERE id=$1", k2, admin)

		res, err := dataproducts.SearchDPKnowledge(readerCtx, q, loadDP(), "cancellation policy", 1)
		if err != nil || len(res.Chunks) != 1 {
			t.Fatalf("top_k=1: %+v %v", res, err)
		}
	})

	base := "/api/v1/data-products/" + dpID.String()
	sql := "SELECT region, email FROM public.policies"
	mcp := func(t *testing.T, tok, name string, args map[string]any) (string, bool) {
		t.Helper()
		rr := doJSONReq(t, h, http.MethodPost, "/api/v1/mcp", tok, "", map[string]any{
			"jsonrpc": "2.0", "id": 1, "method": "tools/call",
			"params": map[string]any{"name": name, "arguments": args},
		}, nil)
		var out struct {
			Result struct {
				Content []struct{ Text string } `json:"content"`
				IsError bool                    `json:"isError"`
			} `json:"result"`
		}
		if rr.Code != 200 || json.Unmarshal(rr.Body.Bytes(), &out) != nil || len(out.Result.Content) == 0 {
			t.Fatalf("mcp %s: %d %s", name, rr.Code, rr.Body.String())
		}
		return out.Result.Content[0].Text, out.Result.IsError
	}

	t.Run("RESTAndMCP", func(t *testing.T) {
		rr := doJSONReq(t, h, http.MethodPost, base+"/search", readerJWT, "", map[string]any{"query": "cancellation policy"}, nil)
		if rr.Code != 200 {
			t.Fatalf("search: %d %s", rr.Code, rr.Body.String())
		}
		contains(t, rr.Body.String(), []string{"publicdoc", "knowledge_sources"}, []string{"secretdoc", "privatedoc", `"rows"`})

		rr = doJSONReq(t, h, http.MethodPost, base+"/search", readerJWT, "", map[string]any{"query": "cancellation policy", "sql": sql}, nil)
		if rr.Code != 200 {
			t.Fatalf("hybrid search: %d %s", rr.Code, rr.Body.String())
		}
		var body map[string]any
		_ = json.Unmarshal(rr.Body.Bytes(), &body)
		rows, _ := body["rows"].([]any)
		if len(rows) != 1 || body["columns"] == nil {
			t.Fatalf("expected one RLS-filtered row: %s", rr.Body.String())
		}
		contains(t, rr.Body.String(), []string{"publicdoc", "ES"}, []string{"ana`acme.com", "bob`acme.com", "secretdoc"})

		rr = doJSONReq(t, h, http.MethodPost, base+"/search", readerJWT, "", map[string]any{"query": "x", "sql": "DELETE FROM public.policies"}, nil)
		if rr.Code != 400 {
			t.Fatalf("write SQL should fail: %d %s", rr.Code, rr.Body.String())
		}
		rr = doJSONReq(t, h, http.MethodPost, base+"/search", readerJWT, "", map[string]any{}, nil)
		if rr.Code != 400 {
			t.Fatalf("empty search should fail: %d %s", rr.Code, rr.Body.String())
		}

		out, isErr := mcp(t, readerJWT, "search_data_product", map[string]any{"data_product_id": dpID.String(), "query": "cancellation policy", "sql": sql})
		if isErr {
			t.Fatalf("mcp search: %s", out)
		}
		contains(t, out, []string{"publicdoc", "rows", "ES"}, []string{"secretdoc", "privatedoc", "ana@acme.com"})
		out, isErr = mcp(t, readerJWT, "describe_data_product", map[string]any{"data_product_id": dpID.String()})
		if isErr {
			t.Fatalf("mcp describe: %s", out)
		}
		contains(t, out, []string{"knowledge_sources", "linked-first", "linked-second"}, []string{"private-collection"})

		var details string
		if err := db.Pool.QueryRow(ctx, "SELECT COALESCE(string_agg(detail::text, ' '), '') FROM gratia.audit_events WHERE action='data_product.search' AND resource_id=$1", dpID.String()).Scan(&details); err != nil {
			t.Fatal(err)
		}
		contains(t, details, []string{`"channel": "api"`, `"channel": "mcp"`, "knowledge_ids", "chunk_count", "row_count"}, []string{"cancellation policy"})

		rr = doJSONReq(t, h, http.MethodGet, "/openapi.json", adminJWT, "", nil, nil)
		contains(t, rr.Body.String(), []string{"/api/v1/data-products/{id}/search"}, nil)
	})

	findAgentTool := func(ids ...uuid.UUID) map[string]agents.Tool {
		list, _, _ := agentrun.BuildToolset(readerCtx, q, db.GratiaAgent{ID: uuid.New(), Name: "hybrid-agent", DataProductIds: ids}, nil, nil, uuid.Nil, "")
		m := map[string]agents.Tool{}
		for _, tl := range list {
			m[tl.Name] = tl
		}
		return m
	}

	t.Run("Agent", func(t *testing.T) {
		ts := findAgentTool(dpID)
		tool, ok := ts["search_data_product"]
		if !ok {
			t.Fatal("agent search_data_product missing")
		}
		out, err := tool.Run(readerCtx, json.RawMessage(js(map[string]any{"data_product": "hybrid_" + suffix, "query": "cancellation policy"})))
		if err != nil {
			t.Fatal(err)
		}
		contains(t, out, []string{"publicdoc"}, []string{"secretdoc", "privatedoc", "unlinkeddoc"})
		if _, err := tool.Run(readerCtx, json.RawMessage(js(map[string]any{"data_product": uuid.NewString(), "query": "x"}))); err == nil {
			t.Fatal("agent searched an unbound data product")
		}
		out, err = ts["list_certified_objects"].Run(readerCtx, json.RawMessage(`{}`))
		if err != nil {
			t.Fatal(err)
		}
		contains(t, out, []string{"knowledge_sources", "linked-first"}, []string{"private-collection"})

		exec("UPDATE gratia.knowledge SET contains_pii=true WHERE id=$1", k1)
		deny, _, _ := agentrun.BuildToolset(readerCtx, q, db.GratiaAgent{ID: uuid.New(), Name: "deny", PiiPolicy: "deny", DataProductIds: []uuid.UUID{dpID}}, nil, nil, uuid.Nil, "")
		for _, tl := range deny {
			if tl.Name == "search_data_product" {
				if _, err := tl.Run(readerCtx, json.RawMessage(js(map[string]any{"data_product": dpID.String(), "query": "cancellation policy"}))); err == nil {
					t.Error("agent with pii_policy=deny read PII knowledge")
				}
			}
		}
		exec("UPDATE gratia.knowledge SET contains_pii=false WHERE id=$1", k1)
	})

	rel := "hybrid_rec_" + suffix
	if err := dataproducts.CreateRecordsTable(ctx, db.Pool, rel, schema); err != nil {
		t.Fatal(err)
	}
	cleanup("DROP TABLE IF EXISTS gratia_records." + rel)
	mat := insert(`INSERT INTO gratia.data_products (name, display_name, status, owner_user_id, records_enabled, records_relation, attribute_schema, source_type, consumption_policy, validation_status)
		VALUES ($1,$1,'draft',$2,true,$3,$4,'knowledge','warn','passed') RETURNING id`, "hybrid_mat_"+suffix, admin, "gratia_records."+rel, schemaRaw)
	cleanup("DELETE FROM gratia.data_products WHERE id=$1", mat)

	t.Run("ProductionGate", func(t *testing.T) {
		exec("UPDATE gratia.data_products SET status='draft' WHERE id=$1", dpID)
		mb := "/api/v1/data-products/" + mat.String()
		for _, c := range []struct{ method, path string }{
			{http.MethodGet, mb + "/records"},
			{http.MethodGet, mb + "/records/x"},
			{http.MethodPost, mb + "/aggregate"},
			{http.MethodPost, base + "/query"},
			{http.MethodPost, base + "/search"},
		} {
			var body any
			if c.method == http.MethodPost {
				body = map[string]any{}
			}
			rr := doJSONReq(t, h, c.method, c.path, adminJWT, "", body, nil)
			if rr.Code != http.StatusConflict || !strings.Contains(rr.Body.String(), "data_product_not_in_production") {
				t.Errorf("%s %s: want 409, got %d %s", c.method, c.path, rr.Code, rr.Body.String())
			}
		}
		for _, c := range []struct {
			name string
			id   uuid.UUID
		}{
			{"list_records", mat}, {"get_record", mat}, {"aggregate_records", mat},
			{"query_sql_data_product", dpID}, {"search_data_product", dpID},
		} {
			out, isErr := mcp(t, adminJWT, c.name, map[string]any{"data_product_id": c.id.String(), "query": "cancellation policy", "op": "count", "record_id": "x"})
			if !isErr || !strings.Contains(out, "data_product_not_in_production") {
				t.Errorf("mcp %s: want production gate, got %s", c.name, out)
			}
		}
		if _, ok := findAgentTool(dpID)["search_data_product"]; ok {
			t.Error("agent exposed search for a draft data product")
		}
		rr := doJSONReq(t, h, http.MethodPost, "/api/v1/knowledge/catalog/products/"+dpID.String()+"/test-query", adminJWT, "", map[string]any{"sql": sql}, nil)
		if rr.Code != 200 {
			t.Errorf("admin test-query on draft: %d %s", rr.Code, rr.Body.String())
		}
		rr = doJSONReq(t, h, http.MethodGet, "/api/v1/knowledge/catalog/products/"+dpID.String(), adminJWT, "", nil, nil)
		if rr.Code != 200 {
			t.Errorf("admin catalog on draft: %d %s", rr.Code, rr.Body.String())
		}

		exec("UPDATE gratia.data_products SET status='published' WHERE id IN ($1,$2)", dpID, mat)
		rr = doJSONReq(t, h, http.MethodGet, mb+"/records", adminJWT, "", nil, nil)
		if rr.Code != 200 {
			t.Errorf("published records: %d %s", rr.Code, rr.Body.String())
		}
		rr = doJSONReq(t, h, http.MethodPost, mb+"/search", adminJWT, "", map[string]any{"sql": sql}, nil)
		if rr.Code != 400 {
			t.Errorf("sql on non-SQL DP: %d %s", rr.Code, rr.Body.String())
		}
		rr = doJSONReq(t, h, http.MethodPost, mb+"/search", adminJWT, "", map[string]any{"query": "cancellation policy"}, nil)
		if rr.Code != 200 || !strings.Contains(rr.Body.String(), `"chunks":[]`) {
			t.Errorf("DP without knowledge: %d %s", rr.Code, rr.Body.String())
		}

		exec("UPDATE gratia.data_products SET consumption_policy='refuse', validation_status='failed' WHERE id=$1", dpID)
		rr = doJSONReq(t, h, http.MethodPost, base+"/search", readerJWT, "", map[string]any{"query": "cancellation policy"}, nil)
		if rr.Code != 409 {
			t.Errorf("refused consumption: %d %s", rr.Code, rr.Body.String())
		}
	})
}
