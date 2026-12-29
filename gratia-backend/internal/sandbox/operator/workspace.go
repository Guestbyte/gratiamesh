package operator

import (
	"archive/tar"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	// LabelAgentSandbox identifies Docker containers managed as agent workspaces.
	LabelAgentSandbox    = "gratiamesh.agent-sandbox"
	LabelAgentSessionID  = "gratiamesh.agent-sandbox.session-id"
	LabelAgentSlot              = "gratiamesh.agent-sandbox.slot"
	LabelAgentNetwork           = "gratiamesh.agent-sandbox.network"
	LabelAgentOCIRuntime        = "gratiamesh.agent-sandbox.oci-runtime"
	K8sLabelAgentSandbox        = "gratiamesh.io/agent-sandbox"
	K8sLabelAgentSandboxNetwork = "gratiamesh.io/agent-sandbox-network"

	DefaultWorkspaceMaxOutputBytes = 256 * 1024
	DefaultWorkspaceMaxFileBytes   = 25 * 1024 * 1024
	DefaultWorkspaceMinFreeBytes   = 1024 * 1024 * 1024 // 1 GiB
)

// WorkspaceCreateInput describes a new ephemeral agent Linux workspace.
type WorkspaceCreateInput struct {
	SessionID   string `json:"session_id"`
	Template    string `json:"template"`
	Image       string `json:"image"`
	Slot        int    `json:"slot"`
	NetworkMode string `json:"network_mode,omitempty"` // "none" (default) or "internet"
	ProxyURL    string `json:"proxy_url,omitempty"`    // forward HTTP/CONNECT proxy URL when NetworkMode == "internet"
	CPULimit    string `json:"cpu_limit,omitempty"`
	MemoryLimit string `json:"memory_limit,omitempty"`
	TTLSeconds      int      `json:"ttl_seconds,omitempty"`
	VaultGitHosts   []string `json:"vault_git_hosts,omitempty"`
	VaultProxyToken string   `json:"vault_proxy_token,omitempty"`
}

// WorkspaceExecInput describes one command execution inside a workspace.
type WorkspaceExecInput struct {
	RuntimeID      string `json:"runtime_id"`
	CommandID      string `json:"command_id"`
	Command        string `json:"command"`
	WorkDir        string `json:"work_dir,omitempty"`
	TimeoutSeconds int    `json:"timeout_seconds,omitempty"`
}

// WorkspaceExecResult is the bounded output of one command execution.
type WorkspaceExecResult struct {
	ExitCode   int    `json:"exit_code"`
	Stdout     string `json:"stdout"`
	Stderr     string `json:"stderr"`
	Truncated  bool   `json:"truncated"`
	TimedOut   bool   `json:"timed_out"`
	Cancelled  bool   `json:"cancelled"`
	DurationMs int64  `json:"duration_ms"`
}

// WorkspaceFile is one regular file transferred into a workspace.
type WorkspaceFile struct {
	Path    string `json:"path"`
	Content []byte `json:"content"`
}

// WorkspacePutFilesInput writes files to /data or /workspace.
type WorkspacePutFilesInput struct {
	RuntimeID string          `json:"runtime_id"`
	Target    string          `json:"target"` // "data" or "workspace"
	Slot      int             `json:"slot,omitempty"`
	Files     []WorkspaceFile `json:"files"`
}

// WorkspaceFileEntry describes a file listed inside /data or /workspace.
type WorkspaceFileEntry struct {
	Path  string `json:"path"`
	Size  int64  `json:"size"`
	IsDir bool   `json:"is_dir"`
}

// WorkspaceInfo describes a live container/pod managed by WorkspaceRuntime.
type WorkspaceInfo struct {
	RuntimeID string `json:"runtime_id"`
	SessionID string `json:"session_id"`
	Slot      int    `json:"slot"`
	Status    string `json:"status"`
}

// WorkspaceRuntime manages ephemeral Linux containers/pods for agent sessions.
// ErrSnapshotTooLarge is returned when a workspace tar.gz snapshot exceeds the configured limit.
var ErrSnapshotTooLarge = errors.New("workspace snapshot exceeds maximum allowed size")

// ErrPersistenceDockerOnly is returned on non-Docker runtimes when persistent snapshots are requested.
var ErrPersistenceDockerOnly = errors.New("persistent workspace snapshots are only supported on Docker runtime")

// WorkspaceRuntimeHealth reports host OCI runtime isolation status (e.g. gVisor runsc).
type WorkspaceRuntimeHealth struct {
	RequestedRuntime  string   `json:"requested_runtime"`
	EffectiveRuntime  string   `json:"effective_runtime"`
	GVisorAvailable   bool     `json:"gvisor_available"`
	FallbackActive    bool     `json:"fallback_active"`
	FallbackAllowed   bool     `json:"fallback_allowed"`
	AvailableRuntimes []string `json:"available_runtimes,omitempty"`
	Error             string   `json:"error,omitempty"`
}

// WorkspaceHealthChecker is an optional extension on WorkspaceRuntime for OCI runtime inspection.
type WorkspaceHealthChecker interface {
	RuntimeHealth(ctx context.Context) WorkspaceRuntimeHealth
}

// WorkspaceStats holds approximate resource usage sampled from the container runtime.
type WorkspaceStats struct {
	CPUSeconds      float64 `json:"cpu_seconds"`
	PeakMemoryBytes int64   `json:"peak_memory_bytes"`
}

type WorkspaceRuntime interface {
	Enabled() bool
	RuntimeName() string // "docker" or "kubernetes"
	Create(ctx context.Context, in WorkspaceCreateInput) (string, error)
	Exec(ctx context.Context, in WorkspaceExecInput) (WorkspaceExecResult, error)
	CancelExec(ctx context.Context, runtimeID, commandID string) error
	PutFiles(ctx context.Context, in WorkspacePutFilesInput) error
	GetFile(ctx context.Context, runtimeID, target, relPath string, maxBytes int64) ([]byte, error)
	ListFiles(ctx context.Context, runtimeID, target, subPath string) ([]WorkspaceFileEntry, error)
	Delete(ctx context.Context, runtimeID string, slot int) error
	List(ctx context.Context) ([]WorkspaceInfo, error)
	ExportWorkspaceTar(ctx context.Context, runtimeID string, maxBytes int64) ([]byte, error)
	ImportWorkspaceTar(ctx context.Context, runtimeID string, tarGz []byte) error
	Stats(ctx context.Context, runtimeID string) (WorkspaceStats, error)
}

var (
	defaultWorkspaceMu sync.RWMutex
	defaultWorkspace   WorkspaceRuntime = &noopWorkspaceRuntime{}
)

func initWorkspaceRuntime() {
	mode := strings.ToLower(strings.TrimSpace(os.Getenv("GRATIA_SANDBOX_OPERATOR")))
	switch mode {
	case "k8s", "kubernetes":
		rt, err := newK8sWorkspaceRuntimeFromEnv()
		if err != nil {
			log.Printf("[sandbox/workspace] k8s init failed: %v (disabled)", err)
			return
		}
		defaultWorkspace = rt
	case "docker":
		rt, err := newRemoteWorkspaceRuntimeFromEnv()
		if err != nil {
			log.Printf("[sandbox/workspace] docker remote init failed: %v (disabled)", err)
			return
		}
		defaultWorkspace = rt
	}
}

// DefaultWorkspace returns the process-wide agent WorkspaceRuntime.
func DefaultWorkspace() WorkspaceRuntime {
	defaultWorkspaceMu.RLock()
	defer defaultWorkspaceMu.RUnlock()
	return defaultWorkspace
}

// SetDefaultWorkspace overrides the process-wide WorkspaceRuntime (for tests).
func SetDefaultWorkspace(rt WorkspaceRuntime) {
	defaultWorkspaceMu.Lock()
	defer defaultWorkspaceMu.Unlock()
	if rt == nil {
		defaultWorkspace = &noopWorkspaceRuntime{}
		return
	}
	defaultWorkspace = rt
}

type noopWorkspaceRuntime struct{}

func (noopWorkspaceRuntime) Enabled() bool       { return false }
func (noopWorkspaceRuntime) RuntimeName() string { return "none" }
func (noopWorkspaceRuntime) Create(context.Context, WorkspaceCreateInput) (string, error) {
	return "", fmt.Errorf("agent workspace runtime disabled (set GRATIA_SANDBOX_OPERATOR=docker|k8s)")
}
func (noopWorkspaceRuntime) Exec(context.Context, WorkspaceExecInput) (WorkspaceExecResult, error) {
	return WorkspaceExecResult{}, fmt.Errorf("agent workspace runtime disabled")
}
func (noopWorkspaceRuntime) CancelExec(context.Context, string, string) error {
	return fmt.Errorf("agent workspace runtime disabled")
}
func (noopWorkspaceRuntime) PutFiles(context.Context, WorkspacePutFilesInput) error {
	return fmt.Errorf("agent workspace runtime disabled")
}
func (noopWorkspaceRuntime) GetFile(context.Context, string, string, string, int64) ([]byte, error) {
	return nil, fmt.Errorf("agent workspace runtime disabled")
}
func (noopWorkspaceRuntime) ListFiles(context.Context, string, string, string) ([]WorkspaceFileEntry, error) {
	return nil, fmt.Errorf("agent workspace runtime disabled")
}
func (noopWorkspaceRuntime) Delete(context.Context, string, int) error {
	return fmt.Errorf("agent workspace runtime disabled")
}
func (noopWorkspaceRuntime) List(context.Context) ([]WorkspaceInfo, error) {
	return nil, nil
}
func (noopWorkspaceRuntime) ExportWorkspaceTar(context.Context, string, int64) ([]byte, error) {
	return nil, fmt.Errorf("agent workspace sandbox runtime is disabled")
}
func (noopWorkspaceRuntime) ImportWorkspaceTar(context.Context, string, []byte) error {
	return fmt.Errorf("agent workspace sandbox runtime is disabled")
}
func (noopWorkspaceRuntime) Stats(context.Context, string) (WorkspaceStats, error) {
	return WorkspaceStats{}, nil
}

// ValidateWorkspaceRelPath validates a relative POSIX path inside /workspace or /data.
func ValidateWorkspaceRelPath(rel string) (string, error) {
	if strings.ContainsRune(rel, 0) {
		return "", fmt.Errorf("invalid path: null byte")
	}
	rel = strings.TrimSpace(strings.ReplaceAll(rel, "\\", "/"))
	rel = strings.TrimPrefix(rel, "./")
	if rel == "" || rel == "." {
		return "", fmt.Errorf("path is required")
	}
	if strings.HasPrefix(rel, "/") {
		return "", fmt.Errorf("absolute path not allowed: %q", rel)
	}
	cleaned := path.Clean(rel)
	if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, "../") || strings.Contains(cleaned, "/../") {
		return "", fmt.Errorf("path traversal not allowed: %q", rel)
	}
	return cleaned, nil
}

// ValidateWorkspaceTarget returns the mount base ("/data" or "/workspace").
func ValidateWorkspaceTarget(target string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(target)) {
	case "data", "/data":
		return "/data", nil
	case "workspace", "/workspace":
		return "/workspace", nil
	default:
		return "", fmt.Errorf("invalid target %q (must be data or workspace)", target)
	}
}

// ValidateWorkDir ensures workDir is /workspace or a clean subpath under /workspace.
func ValidateWorkDir(workDir string) (string, error) {
	workDir = strings.TrimSpace(workDir)
	if workDir == "" || workDir == "." || workDir == "/workspace" {
		return "/workspace", nil
	}
	if strings.ContainsRune(workDir, 0) {
		return "", fmt.Errorf("invalid workdir")
	}
	cleaned := path.Clean(workDir)
	if !strings.HasPrefix(cleaned, "/") {
		cleaned = path.Clean("/workspace/" + cleaned)
	}
	if cleaned != "/workspace" && !strings.HasPrefix(cleaned, "/workspace/") {
		return "", fmt.Errorf("workdir must be inside /workspace: %q", workDir)
	}
	return cleaned, nil
}

// BuildTarArchive packs regular files into an in-memory tar stream.
func BuildTarArchive(files []WorkspaceFile) ([]byte, error) {
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	now := time.Now().UTC()
	for _, f := range files {
		rel, err := ValidateWorkspaceRelPath(f.Path)
		if err != nil {
			return nil, err
		}
		hdr := &tar.Header{
			Name:     rel,
			Mode:     0o644,
			Size:     int64(len(f.Content)),
			ModTime:  now,
			Typeflag: tar.TypeReg,
		}
		if err := tw.WriteHeader(hdr); err != nil {
			return nil, fmt.Errorf("tar header %s: %w", rel, err)
		}
		if _, err := tw.Write(f.Content); err != nil {
			return nil, fmt.Errorf("tar write %s: %w", rel, err)
		}
	}
	if err := tw.Close(); err != nil {
		return nil, fmt.Errorf("tar close: %w", err)
	}
	return buf.Bytes(), nil
}

// ExtractSingleFileFromTar reads exactly one regular file from a tar stream,
// rejecting symlinks, devices, directories, traversal paths, and oversized payloads.
func ExtractSingleFileFromTar(r io.Reader, maxBytes int64) ([]byte, error) {
	if maxBytes <= 0 {
		maxBytes = DefaultWorkspaceMaxFileBytes
	}
	tr := tar.NewReader(r)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			return nil, fmt.Errorf("file not found in archive")
		}
		if err != nil {
			return nil, fmt.Errorf("read tar: %w", err)
		}
		if _, err := ValidateWorkspaceRelPath(hdr.Name); err != nil {
			return nil, fmt.Errorf("unsafe tar entry %q: %w", hdr.Name, err)
		}
		if hdr.Typeflag != tar.TypeReg {
			return nil, fmt.Errorf("only regular files are allowed (got type %q for %s)", hdr.Typeflag, hdr.Name)
		}
		if hdr.Size > maxBytes {
			return nil, fmt.Errorf("file exceeds max size (%d > %d bytes)", hdr.Size, maxBytes)
		}
		limited := io.LimitReader(tr, maxBytes+1)
		data, err := io.ReadAll(limited)
		if err != nil {
			return nil, fmt.Errorf("read file bytes: %w", err)
		}
		if int64(len(data)) > maxBytes {
			return nil, fmt.Errorf("file exceeds max size (%d bytes)", maxBytes)
		}
		return data, nil
	}
}

type boundedBuffer struct {
	mu        sync.Mutex
	buf       bytes.Buffer
	limit     int
	truncated bool
}

func newBoundedBuffer(limit int) *boundedBuffer {
	if limit <= 0 {
		limit = DefaultWorkspaceMaxOutputBytes
	}
	return &boundedBuffer{limit: limit}
}

func (b *boundedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	rem := b.limit - b.buf.Len()
	if rem > 0 {
		if len(p) <= rem {
			_, _ = b.buf.Write(p)
		} else {
			_, _ = b.buf.Write(p[:rem])
			b.truncated = true
		}
	} else if len(p) > 0 {
		b.truncated = true
	}
	return len(p), nil
}

func (b *boundedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func (b *boundedBuffer) Truncated() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.truncated
}

func sanitizeCommandID(id string) string {
	var b strings.Builder
	for _, r := range id {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			b.WriteRune(r)
		}
	}
	s := b.String()
	if s == "" {
		return "cmd"
	}
	if len(s) > 64 {
		s = s[:64]
	}
	return s
}

func parseFindOutput(base, out string) []WorkspaceFileEntry {
	var entries []WorkspaceFileEntry
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		if line == "" {
			continue
		}
		parts := strings.SplitN(line, "\t", 3)
		if len(parts) != 3 {
			continue
		}
		typ, sizeStr, full := parts[0], parts[1], parts[2]
		rel := strings.TrimPrefix(full, base)
		rel = strings.TrimPrefix(rel, "/")
		if rel == "" || rel == "." {
			continue
		}
		var sz int64
		_, _ = fmt.Sscanf(sizeStr, "%d", &sz)
		entries = append(entries, WorkspaceFileEntry{
			Path:  filepath.ToSlash(rel),
			Size:  sz,
			IsDir: typ == "d",
		})
	}
	return entries
}
