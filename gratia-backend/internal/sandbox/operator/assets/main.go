// MCP sandbox runner (Go). Deployed into pods via ConfigMap; not part of the API binary.
package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

const protocolVersion = "2025-03-26"
const defaultExecutionTimeoutSec = 60
const maxExecutionTimeoutSec = 120
const defaultBuildTimeoutSec = 180
const binCacheDir = "/tmp/gratia-cmd-cache"
const mcpKeyHeader = "X-Gratia-MCP-Key"

var (
	seedFile        = envOr("GRATIA_MCP_SEED_FILE", "/app/seed.json")
	sandboxName     = envOr("GRATIA_MCP_SANDBOX", "poc-go")
	snapshotURL     = strings.TrimSpace(os.Getenv("GRATIA_SNAPSHOT_URL"))
	snapshotKey     = envOr("GRATIA_MCP_PUBLISH_KEY", "dev-mcp-key")
	snapshotTTL     = envInt("GRATIA_SNAPSHOT_TTL_SEC", 30)
	buildTimeoutSec = envInt("GRATIA_GO_BUILD_TIMEOUT_SEC", defaultBuildTimeoutSec)
	registryMu      sync.Mutex
	registry        *commandRegistry
	registryAt      time.Time
	registryFP      string

	// Per-source-hash build locks so concurrent tools/call share one compile.
	binBuildMu    sync.Mutex
	binBuildLocks = map[string]*sync.Mutex{}
)

func envOr(k, def string) string {
	if v := strings.TrimSpace(os.Getenv(k)); v != "" {
		return v
	}
	return def
}

func envInt(k string, def int) int {
	v := strings.TrimSpace(os.Getenv(k))
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil || n <= 0 {
		return def
	}
	return n
}

func logf(format string, args ...interface{}) {
	log.Printf("[mcp-runner] "+format, args...)
}

func scrubExecuteEnv(in []string) []string {
	deny := map[string]struct{}{
		"GRATIA_MCP_PUBLISH_KEY": {}, "GRATIA_SANDBOX_RUNTIME_KEY": {},
		"GRATIA_API_KEY": {}, "JWT_SECRET": {},
	}
	out := make([]string, 0, len(in)+1)
	for _, e := range in {
		key, _, _ := strings.Cut(e, "=")
		if _, bad := deny[key]; bad {
			continue
		}
		out = append(out, e)
	}
	port := envOr("GRATIA_RUNTIME_PORT", "9414")
	out = append(out, "GRATIA_RUNTIME_URL=http://127.0.0.1:"+port)
	return out
}

func startRuntimeProxy() {
	apiBase := strings.TrimRight(strings.TrimSpace(os.Getenv("GRATIA_API_BASE_URL")), "/")
	if apiBase == "" {
		logf("runtime helpers disabled (no GRATIA_API_BASE_URL)")
		return
	}
	port := envOr("GRATIA_RUNTIME_PORT", "9414")
	mux := http.NewServeMux()
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]interface{}{"ok": true, "runtime": true})
	})
	mux.HandleFunc("/v1/health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]interface{}{"ok": true, "runtime": true})
	})
	mux.HandleFunc("/v1/invoke", func(w http.ResponseWriter, r *http.Request) {
		proxyRuntime(w, r, apiBase+"/api/v1/sandbox-runtime/invoke")
	})
	mux.HandleFunc("/v1/jobs/", func(w http.ResponseWriter, r *http.Request) {
		id := strings.TrimPrefix(r.URL.Path, "/v1/jobs/")
		proxyRuntime(w, r, apiBase+"/api/v1/sandbox-runtime/jobs/"+id)
	})
	go func() {
		logf("runtime loopback helpers on 127.0.0.1:%s", port)
		if err := http.ListenAndServe("127.0.0.1:"+port, mux); err != nil {
			logf("runtime proxy stopped: %v", err)
		}
	}()
}

func proxyRuntime(w http.ResponseWriter, r *http.Request, target string) {
	var body io.Reader
	if r.Method == http.MethodPost {
		raw, _ := io.ReadAll(r.Body)
		body = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(r.Context(), r.Method, target, body)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	req.Header.Set("Authorization", "Bearer "+snapshotKey)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(resp.StatusCode)
	_, _ = w.Write(raw)
}

func authorizeMCPRequest(r *http.Request) bool {
	expected := []byte(snapshotKey)
	if len(expected) == 0 {
		return false
	}
	got := []byte(r.Header.Get(mcpKeyHeader))
	if len(got) != len(expected) {
		_, _ = subtle.ConstantTimeCompare(expected, expected), false
		return false
	}
	return subtle.ConstantTimeCompare(got, expected) == 1
}

type commandDef struct {
	Description         string
	InputSchema         map[string]interface{}
	SourceCode          string
	ExecutionTimeoutSec int
}

type commandRegistry struct {
	sandbox  map[string]interface{}
	commands map[string]commandDef
}

func normalizeTimeout(raw interface{}) int {
	var n int
	switch v := raw.(type) {
	case float64:
		n = int(v)
	case int:
		n = v
	case string:
		n, _ = strconv.Atoi(v)
	}
	if n <= 0 {
		n = defaultExecutionTimeoutSec
	}
	if n > maxExecutionTimeoutSec {
		n = maxExecutionTimeoutSec
	}
	return n
}

func validateInput(schema map[string]interface{}, payload map[string]interface{}) error {
	if schema == nil {
		return nil
	}
	if t, _ := schema["type"].(string); t == "object" {
		if payload == nil {
			return fmt.Errorf("input must be an object")
		}
		if req, ok := schema["required"].([]interface{}); ok {
			for _, item := range req {
				key, _ := item.(string)
				if key == "" {
					continue
				}
				if _, ok := payload[key]; !ok {
					return fmt.Errorf("missing required field: %s", key)
				}
			}
		}
	}
	return nil
}

func fetchSandboxFromAPI(ctx context.Context) (map[string]interface{}, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, snapshotURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("X-Gratia-MCP-Key", snapshotKey)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("snapshot HTTP %d", res.StatusCode)
	}
	var data map[string]interface{}
	if err := json.NewDecoder(res.Body).Decode(&data); err != nil {
		return nil, err
	}
	if _, ok := data["name"]; !ok {
		data["name"] = sandboxName
	}
	if _, ok := data["commands"]; !ok {
		data["commands"] = []interface{}{}
	}
	return data, nil
}

func loadSandboxFromSeedFile() (map[string]interface{}, error) {
	raw, err := os.ReadFile(seedFile)
	if err != nil {
		return nil, err
	}
	var seed map[string]interface{}
	if err := json.Unmarshal(raw, &seed); err != nil {
		return nil, err
	}
	if name, _ := seed["name"].(string); name == sandboxName {
		if _, ok := seed["commands"]; ok {
			return seed, nil
		}
	}
	if list, ok := seed["sandboxes"].([]interface{}); ok {
		for _, item := range list {
			sb, ok := item.(map[string]interface{})
			if !ok {
				continue
			}
			if name, _ := sb["name"].(string); name == sandboxName {
				return sb, nil
			}
		}
	}
	return nil, fmt.Errorf("sandbox %s not found in %s", sandboxName, seedFile)
}

func loadSandboxDefinition(ctx context.Context) (map[string]interface{}, error) {
	if snapshotURL != "" {
		ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
		defer cancel()
		sb, err := fetchSandboxFromAPI(ctx)
		if err == nil {
			cmds, _ := sb["commands"].([]interface{})
			logf("loaded snapshot from API commands=%d", len(cmds))
			return sb, nil
		}
		logf("snapshot fetch failed, falling back to seed: %v", err)
	}
	return loadSandboxFromSeedFile()
}

func newRegistry(sandbox map[string]interface{}) (*commandRegistry, error) {
	reg := &commandRegistry{
		sandbox:  sandbox,
		commands: map[string]commandDef{},
	}
	cmds, _ := sandbox["commands"].([]interface{})
	for _, raw := range cmds {
		item, ok := raw.(map[string]interface{})
		if !ok {
			continue
		}
		name, _ := item["name"].(string)
		src, _ := item["source_code"].(string)
		if src == "" {
			return nil, fmt.Errorf("command %s missing source_code", name)
		}
		if _, exists := reg.commands[name]; exists {
			return nil, fmt.Errorf("duplicate command name: %s", name)
		}
		schema, _ := item["input_schema"].(map[string]interface{})
		if schema == nil {
			schema = map[string]interface{}{"type": "object"}
		}
		desc, _ := item["description"].(string)
		reg.commands[name] = commandDef{
			Description:         desc,
			InputSchema:         schema,
			SourceCode:          src,
			ExecutionTimeoutSec: normalizeTimeout(item["execution_timeout_sec"]),
		}
	}
	return reg, nil
}

func registryFingerprint(reg *commandRegistry) string {
	if reg == nil {
		return ""
	}
	names := make([]string, 0, len(reg.commands))
	for name := range reg.commands {
		names = append(names, name)
	}
	sort.Strings(names)
	h := sha256.New()
	for _, name := range names {
		_, _ = h.Write([]byte(name))
		_, _ = h.Write([]byte{0})
		_, _ = h.Write([]byte(sourceHash(reg.commands[name].SourceCode)))
		_, _ = h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil))
}

func getRegistry(ctx context.Context) (*commandRegistry, error) {
	registryMu.Lock()
	defer registryMu.Unlock()
	if registry == nil || (snapshotURL != "" && time.Since(registryAt) >= time.Duration(snapshotTTL)*time.Second) {
		sb, err := loadSandboxDefinition(ctx)
		if err != nil {
			return nil, err
		}
		reg, err := newRegistry(sb)
		if err != nil {
			return nil, err
		}
		fp := registryFingerprint(reg)
		codeChanged := fp != registryFP
		registry = reg
		registryAt = time.Now()
		registryFP = fp
		// Publish/deploy updates the snapshot; rebuild only when command source changes.
		if codeChanged {
			go warmCommandBinaries(reg)
		}
	}
	return registry, nil
}

const executeWrapper = `package main

import (
	"encoding/json"
	"os"
)

%s

func main() {
	var msg struct {
		Arguments map[string]interface{} ` + "`json:\"arguments\"`" + `
	}
	if err := json.NewDecoder(os.Stdin).Decode(&msg); err != nil {
		writeErr(err)
		return
	}
	if msg.Arguments == nil {
		msg.Arguments = map[string]interface{}{}
	}
	result, err := Execute(msg.Arguments)
	if err != nil {
		writeErr(err)
		return
	}
	enc := json.NewEncoder(os.Stdout)
	_ = enc.Encode(map[string]interface{}{"ok": true, "result": result})
}

func writeErr(err error) {
	enc := json.NewEncoder(os.Stdout)
	_ = enc.Encode(map[string]interface{}{"ok": false, "error": err.Error()})
	os.Exit(1)
}
`

func killProcessGroup(cmd *exec.Cmd) {
	if cmd == nil || cmd.Process == nil {
		return
	}
	// Negative PID = process group (requires Setpgid on start).
	_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
}

func sourceProgram(sourceCode string) string {
	return fmt.Sprintf(executeWrapper, sourceCode)
}

// executeMainOnly is paired with a full `package main` command.go (user imports + Execute).
const executeMainOnly = `package main

import (
	"encoding/json"
	"os"
)

func main() {
	var msg struct {
		Arguments map[string]interface{} ` + "`json:\"arguments\"`" + `
	}
	if err := json.NewDecoder(os.Stdin).Decode(&msg); err != nil {
		writeErr(err)
		return
	}
	if msg.Arguments == nil {
		msg.Arguments = map[string]interface{}{}
	}
	result, err := Execute(msg.Arguments)
	if err != nil {
		writeErr(err)
		return
	}
	enc := json.NewEncoder(os.Stdout)
	_ = enc.Encode(map[string]interface{}{"ok": true, "result": result})
}

func writeErr(err error) {
	enc := json.NewEncoder(os.Stdout)
	_ = enc.Encode(map[string]interface{}{"ok": false, "error": err.Error()})
	os.Exit(1)
}
`

func isFullPackageSource(sourceCode string) bool {
	return strings.HasPrefix(strings.TrimSpace(sourceCode), "package ")
}

func buildUnit(sourceCode string) string {
	if isFullPackageSource(sourceCode) {
		return executeMainOnly + "\n// --- command.go ---\n" + sourceCode
	}
	return sourceProgram(sourceCode)
}

func sourceHash(sourceCode string) string {
	sum := sha256.Sum256([]byte(buildUnit(sourceCode)))
	return hex.EncodeToString(sum[:])
}

func binLockFor(hash string) *sync.Mutex {
	binBuildMu.Lock()
	defer binBuildMu.Unlock()
	if lk, ok := binBuildLocks[hash]; ok {
		return lk
	}
	lk := &sync.Mutex{}
	binBuildLocks[hash] = lk
	return lk
}

func cachedBinaryPath(hash string) string {
	return filepath.Join(binCacheDir, hash)
}

func binaryReady(path string) bool {
	st, err := os.Stat(path)
	return err == nil && st.Mode().IsRegular() && st.Size() > 0
}

func writeBuildSources(dir, sourceCode string) error {
	if isFullPackageSource(sourceCode) {
		if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte(executeMainOnly), 0o600); err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(dir, "command.go"), []byte(sourceCode), 0o600)
	}
	return os.WriteFile(filepath.Join(dir, "main.go"), []byte(sourceProgram(sourceCode)), 0o600)
}

func compileCommandBinary(sourceCode, binPath string) error {
	dir, err := os.MkdirTemp("", "gratia-build-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)

	if err := writeBuildSources(dir, sourceCode); err != nil {
		return err
	}
	mod := "module gratiaexec\n\ngo 1.26\n"
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte(mod), 0o600); err != nil {
		return err
	}

	if err := os.MkdirAll(binCacheDir, 0o755); err != nil {
		return err
	}
	_ = os.MkdirAll("/tmp/gocache", 0o755)

	tmpOut := binPath + ".building"
	_ = os.Remove(tmpOut)

	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(buildTimeoutSec)*time.Second)
	defer cancel()
	build := exec.CommandContext(ctx, "go", "build", "-o", tmpOut, ".")
	build.Dir = dir
	build.Env = append(os.Environ(),
		"GOCACHE=/tmp/gocache",
		"GOTOOLCHAIN=local",
	)
	build.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	var buildErr bytes.Buffer
	build.Stderr = &buildErr
	if err := build.Run(); err != nil {
		_ = os.Remove(tmpOut)
		if ctx.Err() == context.DeadlineExceeded {
			killProcessGroup(build)
			return fmt.Errorf("go build exceeded %ds limit", buildTimeoutSec)
		}
		killProcessGroup(build)
		msg := strings.TrimSpace(buildErr.String())
		if msg == "" {
			msg = err.Error()
		}
		return fmt.Errorf("go build: %s", msg)
	}
	if err := os.Rename(tmpOut, binPath); err != nil {
		_ = os.Remove(tmpOut)
		return err
	}
	return nil
}

// ensureBinary compiles once per source hash (publish/edit change) and reuses the binary.
func ensureBinary(sourceCode string) (string, error) {
	hash := sourceHash(sourceCode)
	binPath := cachedBinaryPath(hash)
	if binaryReady(binPath) {
		return binPath, nil
	}
	lk := binLockFor(hash)
	lk.Lock()
	defer lk.Unlock()
	if binaryReady(binPath) {
		return binPath, nil
	}
	logf("compile command hash=%s…", hash[:12])
	if err := compileCommandBinary(sourceCode, binPath); err != nil {
		return "", err
	}
	logf("compile ok hash=%s", hash[:12])
	return binPath, nil
}

func warmCommandBinaries(reg *commandRegistry) {
	if reg == nil {
		return
	}
	keep := make(map[string]struct{}, len(reg.commands))
	for name, cmd := range reg.commands {
		hash := sourceHash(cmd.SourceCode)
		keep[hash] = struct{}{}
		path := cachedBinaryPath(hash)
		already := binaryReady(path)
		if _, err := ensureBinary(cmd.SourceCode); err != nil {
			logf("warm compile failed command=%s: %v", name, err)
			continue
		}
		if !already {
			logf("warm compile ready command=%s hash=%s", name, hash[:12])
		}
	}
	pruneBinCache(keep)
}

func pruneBinCache(keep map[string]struct{}) {
	entries, err := os.ReadDir(binCacheDir)
	if err != nil {
		return
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		if strings.HasSuffix(name, ".building") {
			_ = os.Remove(filepath.Join(binCacheDir, name))
			continue
		}
		if _, ok := keep[name]; ok {
			continue
		}
		_ = os.Remove(filepath.Join(binCacheDir, name))
	}
}

func runExecuteWithTimeout(sourceCode string, arguments map[string]interface{}, timeoutSec int) (interface{}, error) {
	binPath, err := ensureBinary(sourceCode)
	if err != nil {
		return nil, err
	}

	payload, err := json.Marshal(map[string]interface{}{"arguments": arguments})
	if err != nil {
		return nil, err
	}

	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(timeoutSec)*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, binPath)
	cmd.Stdin = bytes.NewReader(payload)
	cmd.Env = scrubExecuteEnv(os.Environ())
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			killProcessGroup(cmd)
			return nil, fmt.Errorf("command execution exceeded %ds limit", timeoutSec)
		}
		killProcessGroup(cmd)
		out := strings.TrimSpace(stdout.String())
		if out != "" {
			var msg map[string]interface{}
			if json.Unmarshal([]byte(out), &msg) == nil {
				if ok, _ := msg["ok"].(bool); !ok {
					return nil, fmt.Errorf("%v", msg["error"])
				}
			}
		}
		errMsg := strings.TrimSpace(stderr.String())
		if errMsg == "" {
			errMsg = err.Error()
		}
		return nil, fmt.Errorf("%s", errMsg)
	}

	out := strings.TrimSpace(stdout.String())
	if out == "" {
		return nil, fmt.Errorf("empty worker output: %s", strings.TrimSpace(stderr.String()))
	}
	var msg map[string]interface{}
	if err := json.Unmarshal([]byte(out), &msg); err != nil {
		return nil, fmt.Errorf("parse worker output: %w", err)
	}
	if ok, _ := msg["ok"].(bool); ok {
		return msg["result"], nil
	}
	return nil, fmt.Errorf("%v", msg["error"])
}

func (r *commandRegistry) toolsList() []map[string]interface{} {
	out := make([]map[string]interface{}, 0, len(r.commands))
	for name, cmd := range r.commands {
		out = append(out, map[string]interface{}{
			"name":        name,
			"description": cmd.Description,
			"inputSchema": cmd.InputSchema,
		})
	}
	return out
}

func (r *commandRegistry) call(name string, arguments map[string]interface{}) (interface{}, error) {
	cmd, ok := r.commands[name]
	if !ok {
		return nil, fmt.Errorf("unknown command: %s", name)
	}
	if arguments == nil {
		arguments = map[string]interface{}{}
	}
	if err := validateInput(cmd.InputSchema, arguments); err != nil {
		return nil, err
	}
	return runExecuteWithTimeout(cmd.SourceCode, arguments, cmd.ExecutionTimeoutSec)
}

func writeJSON(w http.ResponseWriter, status int, body interface{}) {
	raw, _ := json.Marshal(body)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(raw)
}

func main() {
	mux := http.NewServeMux()
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		names := []string{}
		registryMu.Lock()
		if registry != nil {
			for k := range registry.commands {
				names = append(names, k)
			}
		}
		registryMu.Unlock()
		snap := interface{}(nil)
		if snapshotURL != "" {
			snap = snapshotURL
		}
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"ok":           true,
			"sandbox":      sandboxName,
			"commands":     names,
			"snapshot_url": snap,
			"runtime":      "go",
			"bin_cache":    binCacheDir,
		})
	})
	mux.HandleFunc("/mcp", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
			return
		}
		if !authorizeMCPRequest(r) {
			logf("POST /mcp unauthorized client=%s", r.RemoteAddr)
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
			return
		}
		logf("POST /mcp client=%s", r.RemoteAddr)
		raw, err := io.ReadAll(r.Body)
		if err != nil {
			writeJSON(w, http.StatusOK, map[string]interface{}{
				"jsonrpc": "2.0", "id": nil,
				"error": map[string]interface{}{"code": -32000, "message": err.Error()},
			})
			return
		}
		var payload map[string]interface{}
		if len(bytes.TrimSpace(raw)) == 0 {
			payload = map[string]interface{}{}
		} else if err := json.Unmarshal(raw, &payload); err != nil {
			writeJSON(w, http.StatusOK, map[string]interface{}{
				"jsonrpc": "2.0", "id": nil,
				"error": map[string]interface{}{"code": -32700, "message": "parse error"},
			})
			return
		}
		requestID := payload["id"]
		method, _ := payload["method"].(string)
		params, _ := payload["params"].(map[string]interface{})
		if params == nil {
			params = map[string]interface{}{}
		}

		reg, err := getRegistry(r.Context())
		if err != nil {
			writeJSON(w, http.StatusOK, map[string]interface{}{
				"jsonrpc": "2.0", "id": requestID,
				"error": map[string]interface{}{"code": -32000, "message": err.Error()},
			})
			return
		}

		switch method {
		case "initialize":
			logf("initialize client=%s", r.RemoteAddr)
			writeJSON(w, http.StatusOK, map[string]interface{}{
				"jsonrpc": "2.0", "id": requestID,
				"result": map[string]interface{}{
					"protocolVersion": protocolVersion,
					"serverInfo":      map[string]string{"name": sandboxName, "version": "phase-0-go"},
					"capabilities":    map[string]interface{}{"tools": map[string]interface{}{}},
				},
			})
		case "tools/list":
			writeJSON(w, http.StatusOK, map[string]interface{}{
				"jsonrpc": "2.0", "id": requestID,
				"result": map[string]interface{}{"tools": reg.toolsList()},
			})
		case "tools/call":
			name, _ := params["name"].(string)
			args, _ := params["arguments"].(map[string]interface{})
			if args == nil {
				args = map[string]interface{}{}
			}
			argsJSON, _ := json.Marshal(args)
			logf("tools/call client=%s tool=%q args=%s", r.RemoteAddr, name, string(argsJSON))
			result, callErr := reg.call(name, args)
			if callErr != nil {
				logf("tools/call error tool=%q err=%s", name, callErr.Error())
				writeJSON(w, http.StatusOK, map[string]interface{}{
					"jsonrpc": "2.0", "id": requestID,
					"error": map[string]interface{}{"code": -32000, "message": callErr.Error()},
				})
				return
			}
			text, _ := json.Marshal(result)
			clipped := string(text)
			if len(clipped) > 300 {
				clipped = clipped[:300] + "…"
			}
			logf("tools/call ok tool=%q result=%s", name, clipped)
			writeJSON(w, http.StatusOK, map[string]interface{}{
				"jsonrpc": "2.0", "id": requestID,
				"result": map[string]interface{}{
					"content": []map[string]interface{}{{"type": "text", "text": string(text)}},
					"isError": false,
				},
			})
		default:
			writeJSON(w, http.StatusOK, map[string]interface{}{
				"jsonrpc": "2.0", "id": requestID,
				"error": map[string]interface{}{"code": -32601, "message": "unknown method: " + method},
			})
		}
	})

	startRuntimeProxy()
	port := envOr("PORT", "8080")
	addr := "0.0.0.0:" + port
	snap := "seed:" + seedFile
	if snapshotURL != "" {
		snap = snapshotURL
	}
	logf("serving sandbox=%s port=%s runtime=go snapshot=%s", sandboxName, port, snap)
	if err := http.ListenAndServe(addr, mux); err != nil {
		log.Fatal(err)
	}
}
