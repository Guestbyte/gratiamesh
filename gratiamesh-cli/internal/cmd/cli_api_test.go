package cmd

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"sync"
	"testing"
)

const (
	dpUUID    = "11111111-1111-4111-8111-111111111111"
	agentUUID = "22222222-2222-4222-8222-222222222222"
	userUUID  = "33333333-3333-4333-8333-333333333333"
	suiteUUID = "44444444-4444-4444-8444-444444444444"
	llmUUID   = "55555555-5555-4555-8555-555555555555"
)

type call struct {
	Method, Path, Query string
	Body                map[string]any
}

// fakeAPI records requests and serves the endpoints the new commands use.
type fakeAPI struct {
	mu    sync.Mutex
	calls []call
}

func (f *fakeAPI) find(method, path string) *call {
	f.mu.Lock()
	defer f.mu.Unlock()
	for i := range f.calls {
		if f.calls[i].Method == method && f.calls[i].Path == path {
			return &f.calls[i]
		}
	}
	return nil
}

func (f *fakeAPI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	c := call{Method: r.Method, Path: r.URL.Path, Query: r.URL.RawQuery}
	if b, _ := io.ReadAll(r.Body); len(strings.TrimSpace(string(b))) > 0 {
		_ = json.Unmarshal(b, &c.Body)
	}
	f.mu.Lock()
	f.calls = append(f.calls, c)
	f.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	p := r.URL.Path
	switch {
	case p == "/api/v1/llm":
		fmt.Fprintf(w, `[{"id":%q,"name":"embed-small"}]`, llmUUID)
	case p == "/api/v1/knowledge/catalog/products":
		fmt.Fprintf(w, `{"items":[{"id":%q,"name":"sales_dp","display_name":"Sales DP","product_key":"sales"}]}`, dpUUID)
	case p == "/api/v1/knowledge/catalog/products/"+dpUUID:
		fmt.Fprintf(w, `{"id":%q,"name":"sales_dp"}`, dpUUID)
	case p == "/api/v1/users":
		fmt.Fprintf(w, `[{"id":%q,"email":"ana@example.com"}]`, userUUID)
	case p == "/api/v1/rbac/groups":
		fmt.Fprint(w, `[{"id":"66666666-6666-4666-8666-666666666666","name":"finance"}]`)
	case p == "/api/v1/agents":
		fmt.Fprintf(w, `[{"id":%q,"name":"Support Bot","indicator":"support-bot"}]`, agentUUID)
	case p == "/api/v1/eval/suites":
		fmt.Fprintf(w, `{"items":[{"id":%q,"name":"suite-a"}]}`, suiteUUID)
	case p == "/api/v1/resource-acl" && r.Method == http.MethodGet:
		fmt.Fprintf(w, `{"resourceType":"data_product","restricted":true,"entries":[{"subject_type":"user","subject_id":%q,"email":"ana@example.com","access_level":"read"}]}`, userUUID)
	case p == "/api/v1/resource-acl":
		fmt.Fprint(w, `{"restricted":false,"entries":[]}`)
	case p == "/api/v1/agents/"+agentUUID+"/effective-access":
		fmt.Fprintf(w, `{"user_id":%q,"agent_allowed":true,"knowledge":[{"id":%q,"name":"kb","allowed":false,"restricted_documents":2}],"data_products":[{"id":%q,"name":"Sales DP","allowed":true,"access_level":"read","row_rules":[{"column_name":"region"}],"masked_columns":{"email":"mask"}}]}`, userUUID, llmUUID, dpUUID)
	case p == "/api/v1/data-products/"+dpUUID+"/row-rules":
		fmt.Fprintf(w, `{"data_product_id":%q,"rules":[{"subject_type":"group","group":"finance","column_name":"region","operator":"eq","value":"ES"}]}`, dpUUID)
	case p == "/api/v1/data-products/"+dpUUID+"/pii":
		fmt.Fprintf(w, `{"data_product_id":%q,"entries":[{"column_name":"email","pii_type":"email","handling":"mask","unmask_group_names":["finance"]}]}`, dpUUID)
	case p == "/api/v1/knowledge":
		fmt.Fprintf(w, `[{"id":%q,"name":"hr-docs"}]`, llmUUID)
	case strings.HasPrefix(p, "/api/v1/knowledge/"+llmUUID+"/documents/") && strings.HasSuffix(p, "/acl"):
		fmt.Fprintf(w, `{"knowledge_id":%q,"allowed_groups":["finance"]}`, llmUUID)
	case p == "/api/v1/data-products/"+dpUUID+"/records" && r.Method == http.MethodGet:
		fmt.Fprint(w, `{"items":[{"id":"r1","external_key":"COM-1","amount":5}],"count":1}`)
	case strings.HasPrefix(p, "/api/v1/data-products/"+dpUUID+"/records"):
		fmt.Fprint(w, `{"id":"r1","external_key":"COM-1"}`)
	default:
		fmt.Fprint(w, `{"ok":true}`)
	}
}

// TestCLIHelperProcess is the subprocess entry point: it runs the CLI with the args after "--".
func TestCLIHelperProcess(t *testing.T) {
	if os.Getenv("GM_CLI_HELPER") != "1" {
		return
	}
	for i, a := range os.Args {
		if a == "--" {
			rootCmd.SetArgs(os.Args[i+1:])
			break
		}
	}
	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, "Error:", err)
		os.Exit(1)
	}
	os.Exit(0)
}

func runCLI(t *testing.T, args ...string) (string, int, *fakeAPI) {
	t.Helper()
	f := &fakeAPI{}
	srv := httptest.NewServer(f)
	defer srv.Close()
	cmd := exec.Command(os.Args[0], append([]string{"-test.run=^TestCLIHelperProcess$", "--"}, args...)...)
	cmd.Env = append(os.Environ(), "GM_CLI_HELPER=1", "GRATIAMESH_SERVER=", "GM_TEST_PW=pw")
	cmd.Args = append(cmd.Args[:len(cmd.Args)-len(args)], append([]string{"--server", srv.URL, "--api-key", "test"}, args...)...)
	out, err := cmd.CombinedOutput()
	code := 0
	if ee, ok := err.(*exec.ExitError); ok {
		code = ee.ExitCode()
	} else if err != nil {
		t.Fatal(err)
	}
	return string(out), code, f
}

func mustCall(t *testing.T, f *fakeAPI, method, path string) *call {
	t.Helper()
	c := f.find(method, path)
	if c == nil {
		f.mu.Lock()
		defer f.mu.Unlock()
		t.Fatalf("missing %s %s; calls=%+v", method, path, f.calls)
	}
	return c
}

func TestResolveLLMIDUsesSingularRoute(t *testing.T) {
	out, code, f := runCLI(t, "knowledge", "create-sftp", "--name", "n", "--sftp-host", "h", "--sftp-user", "u", "--sftp-path", "/p", "--embedding-llm", "embed-small", "--sftp-password-env", "GM_TEST_PW")
	if code != 0 {
		t.Fatalf("code=%d out=%s", code, out)
	}
	mustCall(t, f, "GET", "/api/v1/llm")
	if f.find("GET", "/api/v1/llms") != nil {
		t.Fatal("called /api/v1/llms")
	}
	c := mustCall(t, f, "POST", "/api/v1/knowledge")
	if c.Body["embedding_llm_id"] != llmUUID && !strings.Contains(fmt.Sprint(c.Body), llmUUID) {
		t.Fatalf("llm id not resolved: %v", c.Body)
	}
}

func TestGetDataProductByName(t *testing.T) {
	out, code, f := runCLI(t, "get", "data-products", "SALES_DP")
	if code != 0 {
		t.Fatalf("code=%d out=%s", code, out)
	}
	mustCall(t, f, "GET", "/api/v1/knowledge/catalog/products")
	mustCall(t, f, "GET", "/api/v1/knowledge/catalog/products/"+dpUUID)
	_, code, f = runCLI(t, "get", "data-products", dpUUID)
	if code != 0 || f.find("GET", "/api/v1/knowledge/catalog/products") != nil {
		t.Fatalf("uuid should skip lookup: code=%d", code)
	}
}

func TestEvalSuitesRunAsUser(t *testing.T) {
	out, code, f := runCLI(t, "eval", "suites", "run", "suite-a", "--run-as-user", "ana@example.com")
	if code != 0 {
		t.Fatalf("code=%d out=%s", code, out)
	}
	c := mustCall(t, f, "POST", "/api/v1/eval/suites/"+suiteUUID+"/run")
	if c.Body["run_as_user_id"] != userUUID {
		t.Fatalf("body=%v", c.Body)
	}
	_, code, f = runCLI(t, "eval", "suites", "run", "suite-a")
	c = mustCall(t, f, "POST", "/api/v1/eval/suites/"+suiteUUID+"/run")
	if code != 0 || c.Body != nil {
		t.Fatalf("default run should send no body: code=%d body=%v", code, c.Body)
	}
}

func TestACLCommands(t *testing.T) {
	out, code, f := runCLI(t, "acl", "get", "data_product", "sales_dp")
	if code != 0 || !strings.Contains(out, "ana@example.com") {
		t.Fatalf("code=%d out=%s", code, out)
	}
	c := mustCall(t, f, "GET", "/api/v1/resource-acl")
	if c.Query != "resource_id="+dpUUID+"&resource_type=data_product" {
		t.Fatalf("query=%s", c.Query)
	}

	out, code, f = runCLI(t, "acl", "set", "agent", "support-bot", "--user", userUUID+":write", "--group", "finance")
	if code != 0 {
		t.Fatalf("code=%d out=%s", code, out)
	}
	c = mustCall(t, f, "PUT", "/api/v1/resource-acl")
	entries, _ := c.Body["entries"].([]any)
	if c.Body["resource_id"] != agentUUID || len(entries) != 2 {
		t.Fatalf("body=%v", c.Body)
	}
	u, _ := entries[0].(map[string]any)
	g, _ := entries[1].(map[string]any)
	if u["email"] != "ana@example.com" || u["access_level"] != "write" || g["group"] != "finance" || g["access_level"] != "read" {
		t.Fatalf("entries=%v", entries)
	}

	out, code, f = runCLI(t, "acl", "set", "knowledge", dpUUID, "--clear")
	c = mustCall(t, f, "PUT", "/api/v1/resource-acl")
	if code != 0 || c.Body["resource_type"] != "knowledge" || len(c.Body["entries"].([]any)) != 0 {
		t.Fatalf("clear: code=%d body=%v out=%s", code, c.Body, out)
	}

	out, code, f = runCLI(t, "acl", "effective-access", "support-bot", "--user", "ana@example.com")
	if code != 0 || !strings.Contains(out, "denied") || !strings.Contains(out, "read") {
		t.Fatalf("code=%d out=%s", code, out)
	}
	c = mustCall(t, f, "GET", "/api/v1/agents/"+agentUUID+"/effective-access")
	if c.Query != "user_id="+userUUID {
		t.Fatalf("query=%s", c.Query)
	}
}

func TestDataProductRecordsCommands(t *testing.T) {
	out, code, f := runCLI(t, "dp", "records", "list", "sales_dp", "--limit", "5", "--offset", "10", "--filter", "policy_number=COM-1", "--include-deleted")
	if code != 0 || !strings.Contains(out, "COM-1") {
		t.Fatalf("code=%d out=%s", code, out)
	}
	c := mustCall(t, f, "GET", "/api/v1/data-products/"+dpUUID+"/records")
	for _, want := range []string{"limit=5", "offset=10", "policy_number=COM-1", "include_deleted=true"} {
		if !strings.Contains(c.Query, want) {
			t.Fatalf("query %q missing %s", c.Query, want)
		}
	}

	if out, code, f = runCLI(t, "data-products", "records", "get", dpUUID, "COM-1"); code != 0 {
		t.Fatalf("get: code=%d out=%s", code, out)
	}
	mustCall(t, f, "GET", "/api/v1/data-products/"+dpUUID+"/records/COM-1")

	if out, code, f = runCLI(t, "dp", "records", "upsert", "sales_dp", "--data", `{"amount":7}`, "--external-key", "COM-2"); code != 0 {
		t.Fatalf("upsert: code=%d out=%s", code, out)
	}
	c = mustCall(t, f, "POST", "/api/v1/data-products/"+dpUUID+"/records")
	vals, _ := c.Body["values"].(map[string]any)
	if c.Body["external_key"] != "COM-2" || vals["amount"] != float64(7) {
		t.Fatalf("upsert body=%v", c.Body)
	}

	if out, code, f = runCLI(t, "dp", "records", "delete", "sales_dp", "COM-1", "--yes"); code != 0 {
		t.Fatalf("delete: code=%d out=%s", code, out)
	}
	mustCall(t, f, "DELETE", "/api/v1/data-products/"+dpUUID+"/records/COM-1")

	if out, code, f = runCLI(t, "dp", "materialize", "sales_dp"); code != 0 {
		t.Fatalf("materialize: code=%d out=%s", code, out)
	}
	mustCall(t, f, "POST", "/api/v1/data-products/"+dpUUID+"/materialize")

	if out, code, f = runCLI(t, "dp", "metric-contract", "sales_dp", "--formula", "sum(x)", "--grain", "one row per policy", "--anchors", `["a"]`, "--owner-function", "finance"); code != 0 {
		t.Fatalf("metric: code=%d out=%s", code, out)
	}
	c = mustCall(t, f, "PATCH", "/api/v1/knowledge/catalog/products/"+dpUUID+"/metric-contract")
	if c.Body["formula"] != "sum(x)" || c.Body["grain"] != "one row per policy" || c.Body["owner_function"] != "finance" || fmt.Sprint(c.Body["anchors"]) != "[a]" {
		t.Fatalf("metric body=%v", c.Body)
	}

	if out, code, f = runCLI(t, "dp", "certify", "sales_dp"); code != 0 {
		t.Fatalf("certify: code=%d out=%s", code, out)
	}
	mustCall(t, f, "POST", "/api/v1/knowledge/catalog/products/"+dpUUID+"/certify")
}

func TestRBACV2CLICommands(t *testing.T) {
	// 1. acl rls get & set --clear
	out, code, f := runCLI(t, "acl", "rls", "get", "sales_dp")
	if code != 0 || !strings.Contains(out, "region") {
		t.Fatalf("acl rls get: code=%d out=%s", code, out)
	}
	mustCall(t, f, "GET", "/api/v1/data-products/"+dpUUID+"/row-rules")

	out, code, f = runCLI(t, "acl", "rls", "set", "sales_dp", "--clear")
	if code != 0 {
		t.Fatalf("acl rls set --clear: code=%d out=%s", code, out)
	}
	mustCall(t, f, "PUT", "/api/v1/data-products/"+dpUUID+"/row-rules")

	// 2. dp pii list & set
	out, code, f = runCLI(t, "dp", "pii", "list", "sales_dp")
	if code != 0 || !strings.Contains(out, "email") {
		t.Fatalf("dp pii list: code=%d out=%s", code, out)
	}
	mustCall(t, f, "GET", "/api/v1/data-products/"+dpUUID+"/pii")

	out, code, f = runCLI(t, "dp", "pii", "set", "sales_dp", "email", "--handling", "mask", "--unmask-groups", "finance")
	if code != 0 {
		t.Fatalf("dp pii set: code=%d out=%s", code, out)
	}
	c := mustCall(t, f, "PUT", "/api/v1/data-products/"+dpUUID+"/pii")
	if c.Body["merge"] != true {
		t.Fatalf("expected merge=true in dp pii set body: %+v", c.Body)
	}

	// 3. knowledge docs acl
	docID := "77777777-7777-4777-8777-777777777777"
	out, code, f = runCLI(t, "knowledge", "docs", "acl", "hr-docs", docID, "--groups", "finance")
	if code != 0 {
		t.Fatalf("knowledge docs acl: code=%d out=%s", code, out)
	}
	mustCall(t, f, "PUT", "/api/v1/knowledge/"+llmUUID+"/documents/"+docID+"/acl")

	// 4. acl effective-access V2 details
	out, code, f = runCLI(t, "acl", "effective-access", "support-bot", "--user", "ana@example.com")
	if code != 0 || !strings.Contains(out, "restricted_docs=2") || !strings.Contains(out, "rls=1") || !strings.Contains(out, "pii=email:mask") {
		t.Fatalf("acl effective-access V2 output missing details: code=%d out=%s", code, out)
	}
	mustCall(t, f, "GET", "/api/v1/agents/"+agentUUID+"/effective-access")
}
