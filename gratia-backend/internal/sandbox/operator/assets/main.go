// MCP sandbox runner (Go). Deployed into pods via ConfigMap; not part of the API binary.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

const protocolVersion = "2025-03-26"
const defaultExecutionTimeoutSec = 60

var (
	seedFile     = envOr("GRATIA_MCP_SEED_FILE", "/app/seed.json")
	sandboxName  = envOr("GRATIA_MCP_SANDBOX", "poc-go")
	snapshotURL  = strings.TrimSpace(os.Getenv("GRATIA_SNAPSHOT_URL"))
	snapshotKey  = envOr("GRATIA_MCP_PUBLISH_KEY", "dev-mcp-key")
	snapshotTTL  = envInt("GRATIA_SNAPSHOT_TTL_SEC", 30)
	registryMu   sync.Mutex
	registry     *commandRegistry
	registryAt   time.Time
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
	if n > 3600 {
		n = 3600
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
		registry = reg
		registryAt = time.Now()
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

func runExecuteWithTimeout(sourceCode string, arguments map[string]interface{}, timeoutSec int) (interface{}, error) {
	dir, err := os.MkdirTemp("", "gratia-exec-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)

	mainPath := filepath.Join(dir, "main.go")
	body := fmt.Sprintf(executeWrapper, sourceCode)
	if err := os.WriteFile(mainPath, []byte(body), 0o600); err != nil {
		return nil, err
	}
	mod := "module gratiaexec\n\ngo 1.25\n"
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte(mod), 0o600); err != nil {
		return nil, err
	}

	payload, err := json.Marshal(map[string]interface{}{"arguments": arguments})
	if err != nil {
		return nil, err
	}

	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(timeoutSec)*time.Second)
	defer cancel()
	// Prefer build+exec over `go run` so a timeout can kill a single process tree
	// cleanly. Always set a process group: CommandContext alone only signals `go`,
	// leaving orphan compile/asm children that starve the next call under tight limits.
	_ = os.MkdirAll("/tmp/gocache", 0o755)
	binPath := filepath.Join(dir, "command")
	build := exec.CommandContext(ctx, "go", "build", "-o", binPath, ".")
	build.Dir = dir
	build.Env = append(os.Environ(),
		"GOCACHE=/tmp/gocache",
		"GOTOOLCHAIN=local",
	)
	build.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	var buildErr bytes.Buffer
	build.Stderr = &buildErr
	if err := build.Run(); err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			killProcessGroup(build)
			return nil, fmt.Errorf("command execution exceeded %ds limit", timeoutSec)
		}
		killProcessGroup(build)
		msg := strings.TrimSpace(buildErr.String())
		if msg == "" {
			msg = err.Error()
		}
		return nil, fmt.Errorf("go build: %s", msg)
	}

	cmd := exec.CommandContext(ctx, binPath)
	cmd.Dir = dir
	cmd.Stdin = bytes.NewReader(payload)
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
		})
	})
	mux.HandleFunc("/mcp", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
			return
		}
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
			logf("tools/call tool=%s", name)
			result, callErr := reg.call(name, args)
			if callErr != nil {
				writeJSON(w, http.StatusOK, map[string]interface{}{
					"jsonrpc": "2.0", "id": requestID,
					"error": map[string]interface{}{"code": -32000, "message": callErr.Error()},
				})
				return
			}
			text, _ := json.Marshal(result)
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
