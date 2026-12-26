package cmd

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSQLConnectionsCLI(t *testing.T) {
	const dsUUID = "77777777-7777-4777-8777-777777777777"
	var seen []string
	var lastPutAgent map[string]any
	var lastPutDS map[string]any

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = append(seen, r.Method+" "+r.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/api/v1/datasources" && r.Method == http.MethodGet:
			fmt.Fprintf(w, `[{"id":%q,"name":"meridian-sql","slug":"meridian-sql","kind":"postgres","config":{"host":"pg","sql_access":{"enabled":true,"allowed_schemas":["meridian"]}}}]`, dsUUID)
		case r.URL.Path == "/api/v1/datasources/"+dsUUID && r.Method == http.MethodGet:
			fmt.Fprintf(w, `{"id":%q,"name":"meridian-sql","slug":"meridian-sql","kind":"postgres","config":{"host":"pg","sql_access":{"enabled":true,"allowed_schemas":["meridian"]}}}`, dsUUID)
		case r.URL.Path == "/api/v1/datasources/"+dsUUID && r.Method == http.MethodPut:
			_ = json.NewDecoder(r.Body).Decode(&lastPutDS)
			fmt.Fprintf(w, `{"id":%q,"name":"meridian-sql"}`, dsUUID)
		case r.URL.Path == "/api/v1/datasources/"+dsUUID+"/probe":
			fmt.Fprint(w, `{"ok":true,"status":"ok","message":"connected"}`)
		case r.URL.Path == "/api/v1/datasources/"+dsUUID+"/discover-data-products":
			fmt.Fprint(w, `{"datasource_id":"77777777-7777-4777-8777-777777777777","dry_run":true,"created":0,"candidates":[{"schema":"meridian","relation":"claims","kind":"table","action":"create","status":"in_review"}]}`)
		case r.URL.Path == "/api/v1/knowledge/catalog/products":
			fmt.Fprintf(w, `{"items":[{"id":%q,"name":"meridian_claims","display_name":"meridian.claims"}]}`, dpUUID)
		case r.URL.Path == "/api/v1/knowledge/catalog/products/"+dpUUID+"/test-query":
			fmt.Fprint(w, `{"result":{"columns":["id","status"],"rows":[[1,"open"]]},"trace":{"duration_ms":4,"row_count":1}}`)
		case r.URL.Path == "/api/v1/agents":
			fmt.Fprintf(w, `[{"id":%q,"name":"Support Hub","indicator":"support-hub"}]`, agentUUID)
		case r.URL.Path == "/api/v1/agents/"+agentUUID && r.Method == http.MethodGet:
			fmt.Fprintf(w, `{"id":%q,"name":"Support Hub","agent_type":"leaf","enabled":true,"context_policy":{}}`, agentUUID)
		case r.URL.Path == "/api/v1/agents/"+agentUUID && r.Method == http.MethodPut:
			_ = json.NewDecoder(r.Body).Decode(&lastPutAgent)
			fmt.Fprintf(w, `{"id":%q,"name":"Support Hub"}`, agentUUID)
		default:
			fmt.Fprint(w, `{"ok":true}`)
		}
	}))
	defer srv.Close()

	run := func(args ...string) {
		t.Helper()
		full := append([]string{"--server", srv.URL, "-o", "json"}, args...)
		rootCmd.SetArgs(full)
		if err := rootCmd.Execute(); err != nil {
			t.Fatalf("command %v failed: %v", args, err)
		}
	}

	run("connections", "probe", "meridian-sql")
	run("connections", "sql-access", "get", "meridian-sql")
	run("connections", "sql-access", "set", "meridian-sql", "-d", `{"enabled":true,"allowed_schemas":["meridian"],"max_rows":50}`)
	run("connections", "discover-dp", "meridian-sql", "--schemas", "meridian", "--dry-run")
	run("data-products", "test-query", "meridian_claims", "--sql", "SELECT id, status FROM meridian.claims LIMIT 2")
	run("agents", "sql-connections", "list", "support-hub")
	run("agents", "sql-connections", "set", "support-hub", "--datasource", "meridian-sql", "--schemas", "meridian", "--max-rows", "50")
	run("agents", "sql-connections", "remove", "support-hub", "--datasource", "meridian-sql")

	joined := strings.Join(seen, "\n")
	for _, want := range []string{
		"POST /api/v1/datasources/" + dsUUID + "/probe",
		"PUT /api/v1/datasources/" + dsUUID,
		"POST /api/v1/datasources/" + dsUUID + "/discover-data-products",
		"POST /api/v1/knowledge/catalog/products/" + dpUUID + "/test-query",
		"PUT /api/v1/agents/" + agentUUID,
	} {
		if !strings.Contains(joined, want) {
			t.Fatalf("missing expected call %q in:\n%s", want, joined)
		}
	}
	if lastPutDS == nil {
		t.Fatal("expected PUT datasource payload")
	}
	if lastPutAgent == nil {
		t.Fatal("expected PUT agent payload")
	}
}
