package operator

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"net/url"
	"syscall"
	"time"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/filters"
	dockerimage "github.com/docker/docker/api/types/image"
	"github.com/docker/docker/api/types/mount"
	"github.com/docker/docker/api/types/network"
	"github.com/docker/docker/client"
	"github.com/docker/docker/pkg/stdcopy"
	"github.com/docker/go-units"
)

const (
	envAgentSandboxRoot            = "GRATIA_AGENT_SANDBOX_ROOT"
	defaultAgentSandboxRoot        = "/var/lib/gratiamesh/agent-sandboxes"
	envAgentSandboxDockerNetwork   = "GRATIA_AGENT_SANDBOX_DOCKER_NETWORK"
	defaultAgentSandboxDockerNet   = "gratiamesh_agent_sandbox_web"
	defaultAgentSandboxBridgeIface = "br-gratia-asb"
	envAgentSandboxProxyURL        = "GRATIA_AGENT_SANDBOX_PROXY_URL"
	defaultAgentSandboxProxyURL    = "http://egress-proxy:3128"
	envAgentSandboxDockerRuntime   = "GRATIA_AGENT_SANDBOX_DOCKER_RUNTIME"
	envAgentSandboxRuntimeFallback = "GRATIA_AGENT_SANDBOX_RUNTIME_FALLBACK"
)

type dockerWorkspaceRuntime struct {
	cli             *client.Client
	root            string
	webNetwork      string
	ociRuntime      string
	runtimeFallback bool
}

// NewDockerWorkspaceRuntimeFromEnv connects to the local Docker daemon (used inside sandbox-operator).
func NewDockerWorkspaceRuntimeFromEnv() (WorkspaceRuntime, error) {
	cli, err := client.NewClientWithOpts(client.FromEnv, client.WithAPIVersionNegotiation())
	if err != nil {
		return nil, fmt.Errorf("docker workspace client: %w", err)
	}
	root := strings.TrimSpace(os.Getenv(envAgentSandboxRoot))
	if root == "" {
		root = defaultAgentSandboxRoot
	}
	webNet := strings.TrimSpace(os.Getenv(envAgentSandboxDockerNetwork))
	if webNet == "" {
		webNet = defaultAgentSandboxDockerNet
	}
	ociRuntime := strings.TrimSpace(os.Getenv(envAgentSandboxDockerRuntime))
	fallback := parseBoolDefaultTrue(os.Getenv(envAgentSandboxRuntimeFallback))
	return &dockerWorkspaceRuntime{cli: cli, root: root, webNetwork: webNet, ociRuntime: ociRuntime, runtimeFallback: fallback}, nil
}

func (d *dockerWorkspaceRuntime) ensureInternetNetwork(ctx context.Context) error {
	if _, err := d.cli.NetworkInspect(ctx, d.webNetwork, network.InspectOptions{}); err == nil {
		return nil
	}
	_, err := d.cli.NetworkCreate(ctx, d.webNetwork, network.CreateOptions{
		Driver:   "bridge",
		Internal: true,
		Options: map[string]string{
			"com.docker.network.bridge.name": defaultAgentSandboxBridgeIface,
		},
	})
	if err != nil {
		return fmt.Errorf("create internet sandbox network %s: %w", d.webNetwork, err)
	}
	return nil
}

func (d *dockerWorkspaceRuntime) Enabled() bool       { return true }
func (d *dockerWorkspaceRuntime) RuntimeName() string { return "docker" }

func (d *dockerWorkspaceRuntime) slotDirs(slot int) (wsDir, dataDir string, err error) {
	if slot < 1 || slot > 32 {
		return "", "", fmt.Errorf("invalid slot %d", slot)
	}
	base := filepath.Join(d.root, fmt.Sprintf("slot-%d", slot))
	return filepath.Join(base, "workspace"), filepath.Join(base, "data"), nil
}

func checkMinFreeSpace(dir string, minBytes uint64) error {
	target := dir
	for {
		if _, err := os.Stat(target); err == nil {
			break
		}
		parent := filepath.Dir(target)
		if parent == target {
			break
		}
		target = parent
	}
	var st syscall.Statfs_t
	if err := syscall.Statfs(target, &st); err != nil {
		return fmt.Errorf("statfs %s: %w", target, err)
	}
	avail := st.Bavail * uint64(st.Bsize)
	if avail < minBytes {
		return fmt.Errorf("insufficient free disk space on %s (%d MB free, need >= %d MB)", target, avail/(1024*1024), minBytes/(1024*1024))
	}
	return nil
}

// clearDirNoFollow removes all children inside dir without following symlinks or deleting dir itself.
func clearDirNoFollow(dir string) error {
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, e := range entries {
		p := filepath.Join(dir, e.Name())
		info, lerr := os.Lstat(p)
		if lerr != nil {
			if os.IsNotExist(lerr) {
				continue
			}
			return lerr
		}
		if info.Mode()&os.ModeSymlink != 0 {
			if rerr := os.Remove(p); rerr != nil {
				return rerr
			}
			continue
		}
		if rerr := os.RemoveAll(p); rerr != nil {
			return rerr
		}
	}
	return nil
}

func (d *dockerWorkspaceRuntime) ensureSlotDirs(slot int) (wsDir, dataDir string, err error) {
	wsDir, dataDir, err = d.slotDirs(slot)
	if err != nil {
		return "", "", err
	}
	for _, p := range []string{wsDir, dataDir} {
		if err := os.MkdirAll(p, 0o755); err != nil {
			return "", "", fmt.Errorf("mkdir %s: %w", p, err)
		}
		if err := clearDirNoFollow(p); err != nil {
			return "", "", fmt.Errorf("clear %s: %w", p, err)
		}
		_ = os.Chown(p, 10001, 10001)
	}
	return wsDir, dataDir, nil
}

func (d *dockerWorkspaceRuntime) ensureImage(ctx context.Context, img string) error {
	if _, _, err := d.cli.ImageInspectWithRaw(ctx, img); err == nil {
		return nil
	}
	rc, err := d.cli.ImagePull(ctx, img, dockerimage.PullOptions{})
	if err != nil {
		return fmt.Errorf("pull image %s: %w", img, err)
	}
	defer rc.Close()
	_, _ = io.Copy(io.Discard, rc)
	return nil
}

func (d *dockerWorkspaceRuntime) Create(ctx context.Context, in WorkspaceCreateInput) (string, error) {
	if strings.TrimSpace(in.SessionID) == "" {
		return "", fmt.Errorf("session_id required")
	}
	if strings.TrimSpace(in.Image) == "" {
		return "", fmt.Errorf("image required")
	}
	if err := checkMinFreeSpace(d.root, DefaultWorkspaceMinFreeBytes); err != nil {
		return "", err
	}
	wsDir, dataDir, err := d.ensureSlotDirs(in.Slot)
	if err != nil {
		return "", err
	}
	if err := d.ensureImage(ctx, in.Image); err != nil {
		return "", err
	}

	netMode := normalizeWorkspaceNetworkMode(in.NetworkMode)
	if netMode == "internet" {
		if err := d.ensureInternetNetwork(ctx); err != nil {
			return "", err
		}
	}
	effectiveRT, rtHealth, rtErr := d.resolveOCIRuntime(ctx)
	if rtErr != nil {
		return "", rtErr
	}
	if rtHealth.FallbackActive {
		log.Printf("[sandbox-operator] WARNING: requested OCI runtime %q not found on host (available: %v); falling back to default runtime", rtHealth.RequestedRuntime, rtHealth.AvailableRuntimes)
	}
	cfg, hostCfg, netCfg, err := buildDockerWorkspaceSpec(in, wsDir, dataDir, d.webNetwork)
	if err != nil {
		return "", err
	}
	applyDockerOCIRuntime(cfg, hostCfg, effectiveRT)
	name := "gratia-agent-" + sanitizeCommandID(in.SessionID)
	_ = d.cli.ContainerRemove(ctx, name, container.RemoveOptions{Force: true})

	resp, err := d.cli.ContainerCreate(ctx, cfg, hostCfg, netCfg, nil, name)
	if err != nil {
		return "", fmt.Errorf("create container: %w", err)
	}
	if err := d.cli.ContainerStart(ctx, resp.ID, container.StartOptions{}); err != nil {
		_ = d.cli.ContainerRemove(ctx, resp.ID, container.RemoveOptions{Force: true})
		return "", fmt.Errorf("start container: %w", err)
	}
	return resp.ID, nil
}

func (d *dockerWorkspaceRuntime) verifyManaged(ctx context.Context, runtimeID string) error {
	info, err := d.cli.ContainerInspect(ctx, runtimeID)
	if err != nil {
		return fmt.Errorf("inspect container: %w", err)
	}
	if info.Config == nil || info.Config.Labels[LabelAgentSandbox] != "1" {
		return fmt.Errorf("refusing operation on non-agent-sandbox container %s", runtimeID)
	}
	return nil
}

func (d *dockerWorkspaceRuntime) runRawExec(ctx context.Context, runtimeID string, cmd []string, stdin io.Reader, maxOut int) (stdout, stderr string, exitCode int, truncated bool, err error) {
	execCfg := container.ExecOptions{
		User:         "10001:10001",
		AttachStdin:  stdin != nil,
		AttachStdout: true,
		AttachStderr: true,
		Tty:          false,
		Cmd:          cmd,
	}
	created, err := d.cli.ContainerExecCreate(ctx, runtimeID, execCfg)
	if err != nil {
		return "", "", -1, false, fmt.Errorf("exec create: %w", err)
	}
	attach, err := d.cli.ContainerExecAttach(ctx, created.ID, container.ExecAttachOptions{Tty: false})
	if err != nil {
		return "", "", -1, false, fmt.Errorf("exec attach: %w", err)
	}
	defer attach.Close()

	if stdin != nil {
		go func() {
			_, _ = io.Copy(attach.Conn, stdin)
			_ = attach.CloseWrite()
		}()
	}

	outBuf := newBoundedBuffer(maxOut)
	errBuf := newBoundedBuffer(maxOut)
	copyDone := make(chan error, 1)
	go func() {
		_, cerr := stdcopy.StdCopy(outBuf, errBuf, attach.Reader)
		copyDone <- cerr
	}()

	select {
	case cerr := <-copyDone:
		if cerr != nil && cerr != io.EOF {
			return outBuf.String(), errBuf.String(), -1, outBuf.Truncated() || errBuf.Truncated(), cerr
		}
	case <-ctx.Done():
		attach.Close()
		return outBuf.String(), errBuf.String(), -1, outBuf.Truncated() || errBuf.Truncated(), ctx.Err()
	}

	insp, err := d.cli.ContainerExecInspect(ctx, created.ID)
	if err != nil {
		return outBuf.String(), errBuf.String(), -1, outBuf.Truncated() || errBuf.Truncated(), fmt.Errorf("exec inspect: %w", err)
	}
	return outBuf.String(), errBuf.String(), insp.ExitCode, outBuf.Truncated() || errBuf.Truncated(), nil
}

func (d *dockerWorkspaceRuntime) Exec(ctx context.Context, in WorkspaceExecInput) (WorkspaceExecResult, error) {
	if err := d.verifyManaged(ctx, in.RuntimeID); err != nil {
		return WorkspaceExecResult{}, err
	}
	workDir, err := ValidateWorkDir(in.WorkDir)
	if err != nil {
		return WorkspaceExecResult{}, err
	}
	timeoutSec := in.TimeoutSeconds
	if timeoutSec <= 0 {
		timeoutSec = 120
	}
	if timeoutSec > 600 {
		timeoutSec = 600
	}
	pgidFile := "/tmp/gratia-pgid-" + sanitizeCommandID(in.CommandID)
	execCtx, cancel := context.WithTimeout(ctx, time.Duration(timeoutSec)*time.Second)
	defer cancel()

	start := time.Now()
	stdout, stderr, exitCode, truncated, runErr := d.runRawExec(
		execCtx,
		in.RuntimeID,
		[]string{"/usr/local/bin/gratia-exec-wrapper", pgidFile, workDir, in.Command},
		nil,
		DefaultWorkspaceMaxOutputBytes,
	)
	res := WorkspaceExecResult{
		ExitCode:   exitCode,
		Stdout:     stdout,
		Stderr:     stderr,
		Truncated:  truncated,
		DurationMs: time.Since(start).Milliseconds(),
	}

	cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cleanupCancel()
	if runErr != nil {
		if execCtx.Err() == context.DeadlineExceeded {
			res.TimedOut = true
		} else if ctx.Err() != nil {
			res.Cancelled = true
		}
		_ = d.CancelExec(cleanupCtx, in.RuntimeID, in.CommandID)
		if res.TimedOut || res.Cancelled {
			return res, nil
		}
		return res, runErr
	}
	_ = d.sweepRemainingProcs(cleanupCtx, in.RuntimeID)
	return res, nil
}

func (d *dockerWorkspaceRuntime) CancelExec(ctx context.Context, runtimeID, commandID string) error {
	if err := d.verifyManaged(ctx, runtimeID); err != nil {
		return err
	}
	pgidFile := "/tmp/gratia-pgid-" + sanitizeCommandID(commandID)
	killScript := fmt.Sprintf(
		`if [ -f %q ]; then P=$(cat %q 2>/dev/null); if [ -n "$P" ]; then kill -TERM -- -"$P" 2>/dev/null || true; sleep 1; kill -KILL -- -"$P" 2>/dev/null || true; fi; rm -f %q; fi`,
		pgidFile, pgidFile, pgidFile,
	)
	_, _, _, _, _ = d.runRawExec(ctx, runtimeID, []string{"bash", "-c", killScript}, nil, 4096)
	return d.sweepRemainingProcs(ctx, runtimeID)
}

func (d *dockerWorkspaceRuntime) sweepRemainingProcs(ctx context.Context, runtimeID string) error {
	script := `for p in /proc/[0-9]*; do pid=${p#/proc/}; [ "$pid" -le 2 ] && continue; [ "$pid" = "$$" ] && continue; comm=$(cat "$p/comm" 2>/dev/null || true); [ "$comm" = "sleep" ] && continue; kill -KILL "$pid" 2>/dev/null || true; done`
	_, _, _, _, err := d.runRawExec(ctx, runtimeID, []string{"bash", "-c", script}, nil, 4096)
	return err
}

func (d *dockerWorkspaceRuntime) PutFiles(ctx context.Context, in WorkspacePutFilesInput) error {
	if err := d.verifyManaged(ctx, in.RuntimeID); err != nil {
		return err
	}
	base, err := ValidateWorkspaceTarget(in.Target)
	if err != nil {
		return err
	}
	if len(in.Files) == 0 {
		return nil
	}
	if base == "/data" {
		slot := in.Slot
		if slot <= 0 {
			info, err := d.cli.ContainerInspect(ctx, in.RuntimeID)
			if err != nil {
				return err
			}
			slot, _ = strconv.Atoi(info.Config.Labels[LabelAgentSlot])
		}
		_, dataDir, err := d.slotDirs(slot)
		if err != nil {
			return err
		}
		root, err := os.OpenRoot(dataDir)
		if err != nil {
			return fmt.Errorf("open root %s: %w", dataDir, err)
		}
		defer root.Close()
		for _, f := range in.Files {
			rel, err := ValidateWorkspaceRelPath(f.Path)
			if err != nil {
				return err
			}
			if dir := filepath.Dir(rel); dir != "." && dir != "" {
				if err := mkdirAllInRoot(root, dir); err != nil {
					return err
				}
			}
			fp, err := root.OpenFile(rel, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
			if err != nil {
				return fmt.Errorf("write /data/%s: %w", rel, err)
			}
			if _, err := fp.Write(f.Content); err != nil {
				_ = fp.Close()
				return fmt.Errorf("write /data/%s: %w", rel, err)
			}
			_ = fp.Close()
		}
		return nil
	}

	tarBytes, err := BuildTarArchive(in.Files)
	if err != nil {
		return err
	}
	_, stderr, code, _, err := d.runRawExec(ctx, in.RuntimeID, []string{"tar", "-xf", "-", "-C", "/workspace"}, bytes.NewReader(tarBytes), 16*1024)
	if err != nil {
		return fmt.Errorf("put workspace files: %w", err)
	}
	if code != 0 {
		return fmt.Errorf("tar extract failed (exit %d): %s", code, strings.TrimSpace(stderr))
	}
	return nil
}

func mkdirAllInRoot(root *os.Root, dir string) error {
	parts := strings.Split(filepath.ToSlash(dir), "/")
	cur := ""
	for _, p := range parts {
		if p == "" || p == "." {
			continue
		}
		if cur == "" {
			cur = p
		} else {
			cur = cur + "/" + p
		}
		if err := root.Mkdir(cur, 0o755); err != nil && !os.IsExist(err) {
			return err
		}
	}
	return nil
}

func (d *dockerWorkspaceRuntime) GetFile(ctx context.Context, runtimeID, target, relPath string, maxBytes int64) ([]byte, error) {
	if err := d.verifyManaged(ctx, runtimeID); err != nil {
		return nil, err
	}
	base, err := ValidateWorkspaceTarget(target)
	if err != nil {
		return nil, err
	}
	rel, err := ValidateWorkspaceRelPath(relPath)
	if err != nil {
		return nil, err
	}
	if maxBytes <= 0 {
		maxBytes = DefaultWorkspaceMaxFileBytes
	}

	execCfg := container.ExecOptions{
		User:         "10001:10001",
		AttachStdout: true,
		AttachStderr: true,
		Cmd:          []string{"tar", "-cf", "-", "-C", base, "--", rel},
	}
	created, err := d.cli.ContainerExecCreate(ctx, runtimeID, execCfg)
	if err != nil {
		return nil, fmt.Errorf("getfile exec create: %w", err)
	}
	attach, err := d.cli.ContainerExecAttach(ctx, created.ID, container.ExecAttachOptions{})
	if err != nil {
		return nil, fmt.Errorf("getfile exec attach: %w", err)
	}
	defer attach.Close()

	var tarBuf bytes.Buffer
	errBuf := newBoundedBuffer(8192)
	limitedTar := &limitWriter{w: &tarBuf, limit: maxBytes + 1024*1024}
	if _, err := stdcopy.StdCopy(limitedTar, errBuf, attach.Reader); err != nil && err != io.EOF {
		return nil, fmt.Errorf("getfile copy: %w", err)
	}
	insp, err := d.cli.ContainerExecInspect(ctx, created.ID)
	if err != nil {
		return nil, err
	}
	if insp.ExitCode != 0 {
		return nil, fmt.Errorf("read %s/%s failed: %s", base, rel, strings.TrimSpace(errBuf.String()))
	}
	return ExtractSingleFileFromTar(&tarBuf, maxBytes)
}

type limitWriter struct {
	w     io.Writer
	limit int64
	n     int64
}

func (l *limitWriter) Write(p []byte) (int, error) {
	if l.n+int64(len(p)) > l.limit {
		return 0, fmt.Errorf("archive exceeds max size (%d bytes)", l.limit)
	}
	n, err := l.w.Write(p)
	l.n += int64(n)
	return n, err
}

func (d *dockerWorkspaceRuntime) ListFiles(ctx context.Context, runtimeID, target, subPath string) ([]WorkspaceFileEntry, error) {
	if err := d.verifyManaged(ctx, runtimeID); err != nil {
		return nil, err
	}
	base, err := ValidateWorkspaceTarget(target)
	if err != nil {
		return nil, err
	}
	searchDir := base
	if strings.TrimSpace(subPath) != "" && strings.TrimSpace(subPath) != "." {
		rel, err := ValidateWorkspaceRelPath(subPath)
		if err != nil {
			return nil, err
		}
		searchDir = base + "/" + rel
	}
	stdout, stderr, code, _, err := d.runRawExec(
		ctx,
		runtimeID,
		[]string{"find", searchDir, "-maxdepth", "4", "-mindepth", "1", "-printf", "%y\t%s\t%p\n"},
		nil,
		128*1024,
	)
	if err != nil {
		return nil, err
	}
	if code != 0 && stdout == "" {
		return nil, fmt.Errorf("list %s failed: %s", searchDir, strings.TrimSpace(stderr))
	}
	return parseFindOutput(base, stdout), nil
}

func (d *dockerWorkspaceRuntime) Delete(ctx context.Context, runtimeID string, slot int) error {
	if runtimeID != "" {
		info, err := d.cli.ContainerInspect(ctx, runtimeID)
		if err == nil {
			if info.Config == nil || info.Config.Labels[LabelAgentSandbox] != "1" {
				return fmt.Errorf("refusing to delete non-agent-sandbox container %s", runtimeID)
			}
			if slot <= 0 {
				slot, _ = strconv.Atoi(info.Config.Labels[LabelAgentSlot])
			}
			if rerr := d.cli.ContainerRemove(ctx, runtimeID, container.RemoveOptions{Force: true}); rerr != nil {
				return fmt.Errorf("remove container: %w", rerr)
			}
		}
	}
	if slot > 0 {
		if wsDir, dataDir, err := d.slotDirs(slot); err == nil {
			_ = clearDirNoFollow(wsDir)
			_ = clearDirNoFollow(dataDir)
		}
	}
	return nil
}

func (d *dockerWorkspaceRuntime) List(ctx context.Context) ([]WorkspaceInfo, error) {
	f := filters.NewArgs(filters.Arg("label", LabelAgentSandbox+"=1"))
	list, err := d.cli.ContainerList(ctx, container.ListOptions{All: true, Filters: f})
	if err != nil {
		return nil, err
	}
	out := make([]WorkspaceInfo, 0, len(list))
	for _, c := range list {
		slot, _ := strconv.Atoi(c.Labels[LabelAgentSlot])
		out = append(out, WorkspaceInfo{
			RuntimeID: c.ID,
			SessionID: c.Labels[LabelAgentSessionID],
			Slot:      slot,
			Status:    c.State,
		})
	}
	return out, nil
}

func normalizeWorkspaceNetworkMode(mode string) string {
	if strings.EqualFold(strings.TrimSpace(mode), "internet") {
		return "internet"
	}
	return "none"
}

func workspaceEnvVars() []string {
	return []string{
		"HOME=/tmp",
		"TMPDIR=/tmp",
		"LANG=C.UTF-8",
		"LC_ALL=C.UTF-8",
		"MPLCONFIGDIR=/tmp/matplotlib",
		"PYTHONUNBUFFERED=1",
		"PYTHONUSERBASE=/workspace/.local",
		"PIP_USER=1",
		"PIP_CACHE_DIR=/workspace/.cache/pip",
		"PIP_DISABLE_PIP_VERSION_CHECK=1",
		"GIT_CONFIG_NOSYSTEM=1",
		"PATH=/workspace/.local/bin:/usr/local/bin:/usr/bin:/bin",
	}
}

func buildDockerWorkspaceSpec(in WorkspaceCreateInput, wsDir, dataDir, webNetwork string) (*container.Config, *container.HostConfig, *network.NetworkingConfig, error) {
	cpuQty := in.CPULimit
	if cpuQty == "" {
		cpuQty = "500m"
	}
	memQty := in.MemoryLimit
	if memQty == "" {
		memQty = "512Mi"
	}
	nanoCPUs, err := dockerNanoCPUs(cpuQty)
	if err != nil {
		return nil, nil, nil, err
	}
	memBytes, err := dockerMemoryBytes(memQty)
	if err != nil {
		return nil, nil, nil, err
	}
	ttl := in.TTLSeconds
	if ttl <= 0 || ttl > 3600 {
		ttl = 3600
	}
	netMode := normalizeWorkspaceNetworkMode(in.NetworkMode)
	if webNetwork == "" {
		webNetwork = defaultAgentSandboxDockerNet
	}

	initTrue := true
	pidsLimit := int64(128)
	cfg := &container.Config{
		Image:      in.Image,
		User:       "10001:10001",
		WorkingDir: "/workspace",
		Cmd:        []string{"sleep", strconv.Itoa(ttl)},
		Env:        workspaceEnvVars(),
		Labels: map[string]string{
			LabelAgentSandbox:   "1",
			LabelAgentSessionID: in.SessionID,
			LabelAgentSlot:      strconv.Itoa(in.Slot),
			LabelAgentNetwork:   netMode,
		},
	}
	hostCfg := &container.HostConfig{
		Init:           &initTrue,
		NetworkMode:    "none",
		ReadonlyRootfs: true,
		CapDrop:        []string{"ALL"},
		SecurityOpt:    []string{"no-new-privileges:true"},
		RestartPolicy:  container.RestartPolicy{Name: container.RestartPolicyDisabled},
		LogConfig:      container.LogConfig{Type: "none"},
		Tmpfs: map[string]string{
			"/tmp": "rw,nosuid,nodev,size=64m,mode=1777",
		},
		Mounts: []mount.Mount{
			{Type: mount.TypeBind, Source: wsDir, Target: "/workspace", ReadOnly: false},
			{Type: mount.TypeBind, Source: dataDir, Target: "/data", ReadOnly: true},
		},
		Resources: container.Resources{
			NanoCPUs:   nanoCPUs,
			Memory:     memBytes,
			MemorySwap: memBytes,
			PidsLimit:  &pidsLimit,
			Ulimits: []*units.Ulimit{
				{Name: "nofile", Soft: 1024, Hard: 1024},
				{Name: "fsize", Soft: 268435456, Hard: 268435456},
				{Name: "core", Soft: 0, Hard: 0},
			},
		},
	}
	var netCfg *network.NetworkingConfig
	if netMode == "internet" {
		hostCfg.NetworkMode = container.NetworkMode(webNetwork)
		proxyURL := resolveWorkspaceProxyURL(in.ProxyURL, in.SessionID)
		if proxyURL != "" {
			noProxy := "localhost,127.0.0.1"
			if pu, perr := url.Parse(proxyURL); perr == nil && pu.Hostname() != "" {
				noProxy += "," + pu.Hostname()
			}
			cfg.Env = append(cfg.Env,
				"HTTP_PROXY="+proxyURL,
				"HTTPS_PROXY="+proxyURL,
				"http_proxy="+proxyURL,
				"https_proxy="+proxyURL,
				"NO_PROXY="+noProxy,
				"no_proxy="+noProxy,
			)
			cfg.Env = append(cfg.Env, buildVaultGitEnvVars(proxyURL, in.SessionID, in.VaultProxyToken, in.VaultGitHosts)...)
		}
		netCfg = &network.NetworkingConfig{
			EndpointsConfig: map[string]*network.EndpointSettings{
				webNetwork: {},
			},
		}
	}
	return cfg, hostCfg, netCfg, nil
}

func resolveWorkspaceProxyURL(override, sessionID string) string {
	raw := strings.TrimSpace(override)
	if raw == "" {
		raw = strings.TrimSpace(os.Getenv(envAgentSandboxProxyURL))
	}
	if raw == "" {
		raw = defaultAgentSandboxProxyURL
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return raw
	}
	if u.User == nil && strings.TrimSpace(sessionID) != "" {
		short := sanitizeCommandID(sessionID)
		if len(short) > 16 {
			short = short[:16]
		}
		u.User = url.UserPassword("sess-"+short, "x")
	}
	return u.String()
}

// ExportWorkspaceTar archives /workspace as tar.gz excluding caches (.cache) up to maxBytes.
func (d *dockerWorkspaceRuntime) ExportWorkspaceTar(ctx context.Context, runtimeID string, maxBytes int64) ([]byte, error) {
	if err := d.verifyManaged(ctx, runtimeID); err != nil {
		return nil, err
	}
	if maxBytes <= 0 {
		maxBytes = 256 * 1024 * 1024
	}
	execCfg := container.ExecOptions{
		User:         "10001:10001",
		AttachStdout: true,
		AttachStderr: true,
		Cmd:          []string{"tar", "-czf", "-", "--exclude=./.cache", "--exclude=.cache", "-C", "/workspace", "."},
	}
	created, err := d.cli.ContainerExecCreate(ctx, runtimeID, execCfg)
	if err != nil {
		return nil, fmt.Errorf("export tar exec create: %w", err)
	}
	attach, err := d.cli.ContainerExecAttach(ctx, created.ID, container.ExecAttachOptions{})
	if err != nil {
		return nil, fmt.Errorf("export tar exec attach: %w", err)
	}
	defer attach.Close()

	outBuf := newBoundedBuffer(int(maxBytes))
	errBuf := newBoundedBuffer(8192)
	if _, err := stdcopy.StdCopy(outBuf, errBuf, attach.Reader); err != nil && err != io.EOF {
		return nil, fmt.Errorf("export tar read: %w", err)
	}
	if outBuf.Truncated() {
		return nil, ErrSnapshotTooLarge
	}
	insp, err := d.cli.ContainerExecInspect(ctx, created.ID)
	if err != nil {
		return nil, fmt.Errorf("export tar inspect: %w", err)
	}
	if insp.ExitCode != 0 {
		return nil, fmt.Errorf("tar export failed (exit %d): %s", insp.ExitCode, strings.TrimSpace(errBuf.String()))
	}
	return []byte(outBuf.String()), nil
}

// ImportWorkspaceTar extracts a tar.gz snapshot into /workspace.
func (d *dockerWorkspaceRuntime) ImportWorkspaceTar(ctx context.Context, runtimeID string, tarGz []byte) error {
	if err := d.verifyManaged(ctx, runtimeID); err != nil {
		return err
	}
	if len(tarGz) == 0 {
		return nil
	}
	_, stderr, code, _, err := d.runRawExec(
		ctx,
		runtimeID,
		[]string{"tar", "-xzf", "-", "--no-same-owner", "--no-same-permissions", "-C", "/workspace"},
		bytes.NewReader(tarGz),
		16*1024,
	)
	if err != nil {
		return fmt.Errorf("import tar: %w", err)
	}
	if code != 0 {
		return fmt.Errorf("tar import failed (exit %d): %s", code, strings.TrimSpace(stderr))
	}
	return nil
}

// Stats samples approximate cumulative CPU seconds and peak memory from Docker cgroup stats.
func (d *dockerWorkspaceRuntime) Stats(ctx context.Context, runtimeID string) (WorkspaceStats, error) {
	if err := d.verifyManaged(ctx, runtimeID); err != nil {
		return WorkspaceStats{}, err
	}
	resp, err := d.cli.ContainerStatsOneShot(ctx, runtimeID)
	if err != nil {
		return WorkspaceStats{}, err
	}
	defer resp.Body.Close()
	var st struct {
		CPUStats struct {
			CPUUsage struct {
				TotalUsage uint64 `json:"total_usage"`
			} `json:"cpu_usage"`
		} `json:"cpu_stats"`
		MemoryStats struct {
			Usage    uint64 `json:"usage"`
			MaxUsage uint64 `json:"max_usage"`
		} `json:"memory_stats"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&st); err != nil {
		return WorkspaceStats{}, err
	}
	peak := st.MemoryStats.MaxUsage
	if peak == 0 {
		peak = st.MemoryStats.Usage
	}
	return WorkspaceStats{
		CPUSeconds:      float64(st.CPUStats.CPUUsage.TotalUsage) / 1e9,
		PeakMemoryBytes: int64(peak),
	}, nil
}

func parseBoolDefaultTrue(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "0", "false", "no", "off":
		return false
	default:
		return true
	}
}

func evaluateOCIRuntime(requested string, fallbackAllowed bool, available map[string]struct{}) (string, WorkspaceRuntimeHealth, error) {
	req := strings.TrimSpace(requested)
	names := make([]string, 0, len(available))
	for k := range available {
		names = append(names, k)
	}
	sort.Strings(names)
	_, hasGVisor := available["runsc"]
	health := WorkspaceRuntimeHealth{
		RequestedRuntime:  req,
		EffectiveRuntime:  req,
		GVisorAvailable:   hasGVisor,
		FallbackAllowed:   fallbackAllowed,
		AvailableRuntimes: names,
	}
	if req == "" {
		health.EffectiveRuntime = "runc"
		return "", health, nil
	}
	if _, ok := available[req]; ok {
		return req, health, nil
	}
	if fallbackAllowed {
		health.EffectiveRuntime = "runc"
		health.FallbackActive = true
		return "", health, nil
	}
	err := fmt.Errorf("configured docker runtime %q is not installed on host (available: %s)", req, strings.Join(names, ", "))
	health.EffectiveRuntime = ""
	health.Error = err.Error()
	return "", health, err
}

func (d *dockerWorkspaceRuntime) resolveOCIRuntime(ctx context.Context) (string, WorkspaceRuntimeHealth, error) {
	info, err := d.cli.Info(ctx)
	if err != nil {
		if d.ociRuntime == "" {
			return "", WorkspaceRuntimeHealth{EffectiveRuntime: "runc", FallbackAllowed: d.runtimeFallback, Error: err.Error()}, nil
		}
		if d.runtimeFallback {
			return "", WorkspaceRuntimeHealth{
				RequestedRuntime: d.ociRuntime,
				EffectiveRuntime: "runc",
				FallbackActive:   true,
				FallbackAllowed:  true,
				Error:            err.Error(),
			}, nil
		}
		return "", WorkspaceRuntimeHealth{RequestedRuntime: d.ociRuntime, FallbackAllowed: false, Error: err.Error()}, fmt.Errorf("inspect docker runtimes: %w", err)
	}
	avail := make(map[string]struct{}, len(info.Runtimes))
	for k := range info.Runtimes {
		avail[k] = struct{}{}
	}
	return evaluateOCIRuntime(d.ociRuntime, d.runtimeFallback, avail)
}

func (d *dockerWorkspaceRuntime) RuntimeHealth(ctx context.Context) WorkspaceRuntimeHealth {
	_, health, _ := d.resolveOCIRuntime(ctx)
	return health
}

func applyDockerOCIRuntime(cfg *container.Config, hostCfg *container.HostConfig, effectiveRuntime string) {
	if effectiveRuntime == "" {
		return
	}
	hostCfg.Runtime = effectiveRuntime
	if cfg.Labels == nil {
		cfg.Labels = map[string]string{}
	}
	cfg.Labels[LabelAgentOCIRuntime] = effectiveRuntime
}

// buildVaultGitEnvVars configures Git inside the sandbox to route HTTPS clones through
// egress-proxy's /vault-git/<host>/ endpoint using only an ephemeral per-session proxy token.
func buildVaultGitEnvVars(proxyURL, sessionID, vaultToken string, hosts []string) []string {
	if len(hosts) == 0 || strings.TrimSpace(vaultToken) == "" || strings.TrimSpace(sessionID) == "" {
		return nil
	}
	u, err := url.Parse(proxyURL)
	if err != nil || u.Host == "" {
		return nil
	}
	scheme := u.Scheme
	if scheme == "" {
		scheme = "http"
	}
	out := []string{"GIT_TERMINAL_PROMPT=0"}
	idx := 0
	for _, h := range hosts {
		host := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(h), "."))
		if host == "" {
			continue
		}
		base := &url.URL{
			Scheme: scheme,
			User:   url.UserPassword("sess-"+strings.TrimSpace(sessionID), strings.TrimSpace(vaultToken)),
			Host:   u.Host,
			Path:   "/vault-git/" + host + "/",
		}
		out = append(out,
			fmt.Sprintf("GIT_CONFIG_KEY_%d=url.%s.insteadOf", idx, base.String()),
			fmt.Sprintf("GIT_CONFIG_VALUE_%d=https://%s/", idx, host),
		)
		idx++
	}
	if idx == 0 {
		return nil
	}
	out = append(out, fmt.Sprintf("GIT_CONFIG_COUNT=%d", idx))
	return out
}
