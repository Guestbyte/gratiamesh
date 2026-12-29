package operator

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/kubernetes/scheme"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/remotecommand"
	"k8s.io/client-go/util/exec"
)

const (
	envK8sAgentSandboxNamespace     = "GRATIA_AGENT_SANDBOX_NAMESPACE"
	defaultK8sAgentSandboxNamespace = "gratia-agent-sandboxes"
)

type k8sWorkspaceRuntime struct {
	clientset kubernetes.Interface
	restCfg   *rest.Config
	namespace string
}

func newK8sWorkspaceRuntimeFromEnv() (WorkspaceRuntime, error) {
	ns := strings.TrimSpace(os.Getenv(envK8sAgentSandboxNamespace))
	if ns == "" {
		ns = defaultK8sAgentSandboxNamespace
	}
	cfg, err := restInClusterOrKubeconfig()
	if err != nil {
		return nil, err
	}
	cs, err := kubernetes.NewForConfig(cfg)
	if err != nil {
		return nil, fmt.Errorf("k8s workspace client: %w", err)
	}
	return &k8sWorkspaceRuntime{clientset: cs, restCfg: cfg, namespace: ns}, nil
}

func (k *k8sWorkspaceRuntime) Enabled() bool       { return true }
func (k *k8sWorkspaceRuntime) RuntimeName() string { return "kubernetes" }

func (k *k8sWorkspaceRuntime) Create(ctx context.Context, in WorkspaceCreateInput) (string, error) {
	if strings.TrimSpace(in.SessionID) == "" {
		return "", fmt.Errorf("session_id required")
	}
	if strings.TrimSpace(in.Image) == "" {
		return "", fmt.Errorf("image required")
	}
	if normalizeWorkspaceNetworkMode(in.NetworkMode) == "internet" {
		return "", fmt.Errorf("sandbox internet egress allowlist is only supported on Docker runtime (not Kubernetes)")
	}
	pod := buildK8sWorkspacePod(k.namespace, in)
	podName := pod.Name

	if _, err := k.clientset.CoreV1().Pods(k.namespace).Create(ctx, pod, metav1.CreateOptions{}); err != nil {
		return "", fmt.Errorf("create pod: %w", err)
	}
	if err := k.waitPodRunning(ctx, podName, 90*time.Second); err != nil {
		_ = k.Delete(context.Background(), podName, in.Slot)
		return "", err
	}
	return podName, nil
}

func (k *k8sWorkspaceRuntime) waitPodRunning(ctx context.Context, podName string, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		p, err := k.clientset.CoreV1().Pods(k.namespace).Get(ctx, podName, metav1.GetOptions{})
		if err != nil {
			return err
		}
		switch p.Status.Phase {
		case corev1.PodRunning:
			return nil
		case corev1.PodFailed, corev1.PodSucceeded:
			return fmt.Errorf("pod %s exited early (phase %s)", podName, p.Status.Phase)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(400 * time.Millisecond):
		}
	}
	return fmt.Errorf("timed out waiting for pod %s to start", podName)
}

func (k *k8sWorkspaceRuntime) verifyManaged(ctx context.Context, podName string) error {
	p, err := k.clientset.CoreV1().Pods(k.namespace).Get(ctx, podName, metav1.GetOptions{})
	if err != nil {
		return fmt.Errorf("get pod: %w", err)
	}
	if p.Labels[K8sLabelAgentSandbox] != "true" {
		return fmt.Errorf("refusing operation on non-agent-sandbox pod %s", podName)
	}
	return nil
}

func (k *k8sWorkspaceRuntime) execInContainer(ctx context.Context, podName, containerName string, cmd []string, stdin io.Reader, stdout, stderr io.Writer) (int, error) {
	req := k.clientset.CoreV1().RESTClient().Post().
		Resource("pods").
		Name(podName).
		Namespace(k.namespace).
		SubResource("exec").
		VersionedParams(&corev1.PodExecOptions{
			Container: containerName,
			Command:   cmd,
			Stdin:     stdin != nil,
			Stdout:    stdout != nil,
			Stderr:    stderr != nil,
			TTY:       false,
		}, scheme.ParameterCodec)

	wsExec, wsErr := remotecommand.NewWebSocketExecutor(k.restCfg, http.MethodGet, req.URL().String())
	spdyExec, spdyErr := remotecommand.NewSPDYExecutor(k.restCfg, http.MethodPost, req.URL())
	var executor remotecommand.Executor
	switch {
	case wsErr == nil && spdyErr == nil:
		var err error
		executor, err = remotecommand.NewFallbackExecutor(wsExec, spdyExec, func(err error) bool { return err != nil })
		if err != nil {
			return -1, err
		}
	case spdyErr == nil:
		executor = spdyExec
	case wsErr == nil:
		executor = wsExec
	default:
		return -1, fmt.Errorf("k8s exec init: ws=%v spdy=%v", wsErr, spdyErr)
	}

	err := executor.StreamWithContext(ctx, remotecommand.StreamOptions{
		Stdin:  stdin,
		Stdout: stdout,
		Stderr: stderr,
		Tty:    false,
	})
	if err != nil {
		if codeErr, ok := err.(exec.CodeExitError); ok {
			return codeErr.ExitStatus(), nil
		}
		return -1, err
	}
	return 0, nil
}

func (k *k8sWorkspaceRuntime) Exec(ctx context.Context, in WorkspaceExecInput) (WorkspaceExecResult, error) {
	if err := k.verifyManaged(ctx, in.RuntimeID); err != nil {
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

	outBuf := newBoundedBuffer(DefaultWorkspaceMaxOutputBytes)
	errBuf := newBoundedBuffer(DefaultWorkspaceMaxOutputBytes)
	start := time.Now()
	exitCode, runErr := k.execInContainer(
		execCtx,
		in.RuntimeID,
		"agent",
		[]string{"/usr/local/bin/gratia-exec-wrapper", pgidFile, workDir, in.Command},
		nil,
		outBuf,
		errBuf,
	)
	res := WorkspaceExecResult{
		ExitCode:   exitCode,
		Stdout:     outBuf.String(),
		Stderr:     errBuf.String(),
		Truncated:  outBuf.Truncated() || errBuf.Truncated(),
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
		_ = k.CancelExec(cleanupCtx, in.RuntimeID, in.CommandID)
		if res.TimedOut || res.Cancelled {
			return res, nil
		}
		return res, runErr
	}
	_ = k.sweepRemainingProcs(cleanupCtx, in.RuntimeID)
	return res, nil
}

func (k *k8sWorkspaceRuntime) CancelExec(ctx context.Context, runtimeID, commandID string) error {
	if err := k.verifyManaged(ctx, runtimeID); err != nil {
		return err
	}
	pgidFile := "/tmp/gratia-pgid-" + sanitizeCommandID(commandID)
	killScript := fmt.Sprintf(
		`if [ -f %q ]; then P=$(cat %q 2>/dev/null); if [ -n "$P" ]; then kill -TERM -- -"$P" 2>/dev/null || true; sleep 1; kill -KILL -- -"$P" 2>/dev/null || true; fi; rm -f %q; fi`,
		pgidFile, pgidFile, pgidFile,
	)
	_, _ = k.execInContainer(ctx, runtimeID, "agent", []string{"bash", "-c", killScript}, nil, io.Discard, io.Discard)
	return k.sweepRemainingProcs(ctx, runtimeID)
}

func (k *k8sWorkspaceRuntime) sweepRemainingProcs(ctx context.Context, runtimeID string) error {
	script := `for p in /proc/[0-9]*; do pid=${p#/proc/}; [ "$pid" -le 2 ] && continue; [ "$pid" = "$$" ] && continue; comm=$(cat "$p/comm" 2>/dev/null || true); [ "$comm" = "sleep" ] && continue; kill -KILL "$pid" 2>/dev/null || true; done`
	_, err := k.execInContainer(ctx, runtimeID, "agent", []string{"bash", "-c", script}, nil, io.Discard, io.Discard)
	return err
}

func (k *k8sWorkspaceRuntime) PutFiles(ctx context.Context, in WorkspacePutFilesInput) error {
	if err := k.verifyManaged(ctx, in.RuntimeID); err != nil {
		return err
	}
	base, err := ValidateWorkspaceTarget(in.Target)
	if err != nil {
		return err
	}
	if len(in.Files) == 0 {
		return nil
	}
	tarBytes, err := BuildTarArchive(in.Files)
	if err != nil {
		return err
	}
	containerName := "agent"
	if base == "/data" {
		containerName = "data-loader"
	}
	errBuf := newBoundedBuffer(8192)
	code, err := k.execInContainer(ctx, in.RuntimeID, containerName, []string{"tar", "-xf", "-", "-C", base}, bytes.NewReader(tarBytes), io.Discard, errBuf)
	if err != nil {
		return fmt.Errorf("k8s put files: %w", err)
	}
	if code != 0 {
		return fmt.Errorf("k8s tar extract failed (exit %d): %s", code, strings.TrimSpace(errBuf.String()))
	}
	return nil
}

func (k *k8sWorkspaceRuntime) GetFile(ctx context.Context, runtimeID, target, relPath string, maxBytes int64) ([]byte, error) {
	if err := k.verifyManaged(ctx, runtimeID); err != nil {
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
	var tarBuf bytes.Buffer
	errBuf := newBoundedBuffer(8192)
	limitedTar := &limitWriter{w: &tarBuf, limit: maxBytes + 1024*1024}
	code, err := k.execInContainer(ctx, runtimeID, "agent", []string{"tar", "-cf", "-", "-C", base, "--", rel}, nil, limitedTar, errBuf)
	if err != nil {
		return nil, err
	}
	if code != 0 {
		return nil, fmt.Errorf("read %s/%s failed: %s", base, rel, strings.TrimSpace(errBuf.String()))
	}
	return ExtractSingleFileFromTar(&tarBuf, maxBytes)
}

func (k *k8sWorkspaceRuntime) ListFiles(ctx context.Context, runtimeID, target, subPath string) ([]WorkspaceFileEntry, error) {
	if err := k.verifyManaged(ctx, runtimeID); err != nil {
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
	outBuf := newBoundedBuffer(128 * 1024)
	errBuf := newBoundedBuffer(8192)
	code, err := k.execInContainer(ctx, runtimeID, "agent", []string{"find", searchDir, "-maxdepth", "4", "-mindepth", "1", "-printf", "%y\t%s\t%p\n"}, nil, outBuf, errBuf)
	if err != nil {
		return nil, err
	}
	if code != 0 && outBuf.String() == "" {
		return nil, fmt.Errorf("list %s failed: %s", searchDir, strings.TrimSpace(errBuf.String()))
	}
	return parseFindOutput(base, outBuf.String()), nil
}

func (k *k8sWorkspaceRuntime) Delete(ctx context.Context, runtimeID string, _ int) error {
	if runtimeID == "" {
		return nil
	}
	if err := k.verifyManaged(ctx, runtimeID); err != nil {
		if apierrors.IsNotFound(err) {
			return nil
		}
		return err
	}
	if err := k.clientset.CoreV1().Pods(k.namespace).Delete(ctx, runtimeID, metav1.DeleteOptions{}); err != nil && !apierrors.IsNotFound(err) {
		return fmt.Errorf("delete pod: %w", err)
	}
	return nil
}

func (k *k8sWorkspaceRuntime) List(ctx context.Context) ([]WorkspaceInfo, error) {
	list, err := k.clientset.CoreV1().Pods(k.namespace).List(ctx, metav1.ListOptions{
		LabelSelector: K8sLabelAgentSandbox + "=true",
	})
	if err != nil {
		return nil, err
	}
	out := make([]WorkspaceInfo, 0, len(list.Items))
	for _, p := range list.Items {
		out = append(out, WorkspaceInfo{
			RuntimeID: p.Name,
			SessionID: p.Labels["gratiamesh.io/session"],
			Status:    string(p.Status.Phase),
		})
	}
	return out, nil
}

func buildK8sWorkspacePod(namespace string, in WorkspaceCreateInput) *corev1.Pod {
	podName := "gratia-agent-" + strings.ToLower(sanitizeCommandID(in.SessionID))
	if len(podName) > 63 {
		podName = podName[:63]
	}
	ttl := int64(in.TTLSeconds)
	if ttl <= 0 || ttl > 3600 {
		ttl = 3600
	}
	cpuLimit := in.CPULimit
	if cpuLimit == "" {
		cpuLimit = "500m"
	}
	memLimit := in.MemoryLimit
	if memLimit == "" {
		memLimit = "512Mi"
	}
	netMode := normalizeWorkspaceNetworkMode(in.NetworkMode)
	f := false
	t := true
	uidAgent := int64(10001)
	uidLoader := int64(10002)
	gid := int64(10001)
	grace := int64(5)
	wsSize := resource.MustParse("512Mi")
	dataSize := resource.MustParse("256Mi")
	tmpSize := resource.MustParse("64Mi")

	return &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name:      podName,
			Namespace: namespace,
			Labels: map[string]string{
				K8sLabelAgentSandbox:        "true",
				K8sLabelAgentSandboxNetwork: netMode,
				"gratiamesh.io/session":     sanitizeCommandID(in.SessionID),
			},
		},
		Spec: corev1.PodSpec{
			RestartPolicy:                 corev1.RestartPolicyNever,
			ActiveDeadlineSeconds:         &ttl,
			TerminationGracePeriodSeconds: &grace,
			AutomountServiceAccountToken:  &f,
			EnableServiceLinks:            &f,
			SecurityContext: &corev1.PodSecurityContext{
				RunAsNonRoot: &t,
				RunAsUser:    &uidAgent,
				RunAsGroup:   &gid,
				FSGroup:      &gid,
				SeccompProfile: &corev1.SeccompProfile{
					Type: corev1.SeccompProfileTypeRuntimeDefault,
				},
			},
			Containers: []corev1.Container{
				{
					Name:       "agent",
					Image:      in.Image,
					Command:    []string{"sleep", strconv.FormatInt(ttl, 10)},
					WorkingDir: "/workspace",
					Env: []corev1.EnvVar{
						{Name: "HOME", Value: "/tmp"},
						{Name: "TMPDIR", Value: "/tmp"},
						{Name: "LANG", Value: "C.UTF-8"},
						{Name: "LC_ALL", Value: "C.UTF-8"},
						{Name: "MPLCONFIGDIR", Value: "/tmp/matplotlib"},
						{Name: "PYTHONUNBUFFERED", Value: "1"},
						{Name: "PYTHONUSERBASE", Value: "/workspace/.local"},
						{Name: "PIP_USER", Value: "1"},
						{Name: "PIP_CACHE_DIR", Value: "/workspace/.cache/pip"},
						{Name: "PIP_DISABLE_PIP_VERSION_CHECK", Value: "1"},
						{Name: "GIT_CONFIG_NOSYSTEM", Value: "1"},
						{Name: "PATH", Value: "/workspace/.local/bin:/usr/local/bin:/usr/bin:/bin"},
					},
					SecurityContext: &corev1.SecurityContext{
						AllowPrivilegeEscalation: &f,
						ReadOnlyRootFilesystem:   &t,
						Capabilities:             &corev1.Capabilities{Drop: []corev1.Capability{"ALL"}},
					},
					Resources: corev1.ResourceRequirements{
						Requests: corev1.ResourceList{
							corev1.ResourceCPU:    resource.MustParse("100m"),
							corev1.ResourceMemory: resource.MustParse("128Mi"),
						},
						Limits: corev1.ResourceList{
							corev1.ResourceCPU:              resource.MustParse(cpuLimit),
							corev1.ResourceMemory:           resource.MustParse(memLimit),
							corev1.ResourceEphemeralStorage: resource.MustParse("800Mi"),
						},
					},
					VolumeMounts: []corev1.VolumeMount{
						{Name: "workspace", MountPath: "/workspace"},
						{Name: "data", MountPath: "/data", ReadOnly: true},
						{Name: "tmp", MountPath: "/tmp"},
					},
				},
				{
					Name:    "data-loader",
					Image:   in.Image,
					Command: []string{"sleep", strconv.FormatInt(ttl, 10)},
					SecurityContext: &corev1.SecurityContext{
						RunAsUser:                &uidLoader,
						RunAsGroup:               &gid,
						AllowPrivilegeEscalation: &f,
						ReadOnlyRootFilesystem:   &t,
						Capabilities:             &corev1.Capabilities{Drop: []corev1.Capability{"ALL"}},
					},
					Resources: corev1.ResourceRequirements{
						Requests: corev1.ResourceList{
							corev1.ResourceCPU:    resource.MustParse("10m"),
							corev1.ResourceMemory: resource.MustParse("16Mi"),
						},
						Limits: corev1.ResourceList{
							corev1.ResourceCPU:    resource.MustParse("100m"),
							corev1.ResourceMemory: resource.MustParse("64Mi"),
						},
					},
					VolumeMounts: []corev1.VolumeMount{
						{Name: "data", MountPath: "/data"},
					},
				},
			},
			Volumes: []corev1.Volume{
				{Name: "workspace", VolumeSource: corev1.VolumeSource{EmptyDir: &corev1.EmptyDirVolumeSource{SizeLimit: &wsSize}}},
				{Name: "data", VolumeSource: corev1.VolumeSource{EmptyDir: &corev1.EmptyDirVolumeSource{SizeLimit: &dataSize}}},
				{Name: "tmp", VolumeSource: corev1.VolumeSource{EmptyDir: &corev1.EmptyDirVolumeSource{Medium: corev1.StorageMediumMemory, SizeLimit: &tmpSize}}},
			},
		},
	}
}

func (k *k8sWorkspaceRuntime) ExportWorkspaceTar(context.Context, string, int64) ([]byte, error) {
	return nil, ErrPersistenceDockerOnly
}

func (k *k8sWorkspaceRuntime) ImportWorkspaceTar(context.Context, string, []byte) error {
	return ErrPersistenceDockerOnly
}

func (k *k8sWorkspaceRuntime) Stats(context.Context, string) (WorkspaceStats, error) {
	return WorkspaceStats{}, nil
}
