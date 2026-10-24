package operator

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/filters"
	dockerimage "github.com/docker/docker/api/types/image"
	"github.com/docker/docker/api/types/mount"
	"github.com/docker/docker/api/types/network"
	"github.com/docker/docker/client"
	"github.com/docker/go-connections/nat"
)

const (
	labelSandbox     = "gratiamesh.sandbox"
	labelSandboxName = "gratiamesh.sandbox.name"
	envDockerNetInternal = "GRATIA_MCP_DOCKER_NETWORK_INTERNAL"
	envDockerNetWeb      = "GRATIA_MCP_DOCKER_NETWORK_WEB"
	defaultDockerNetInternal = "gratiamesh_mcp_isolated"
	defaultDockerNetWeb      = "gratiamesh_mcp_web"
)

type dockerOperator struct {
	cli *client.Client
}

// NewDockerOperatorFromEnv connects to the local Docker engine.
func NewDockerOperatorFromEnv() (Operator, error) {
	cli, err := client.NewClientWithOpts(client.FromEnv, client.WithAPIVersionNegotiation())
	if err != nil {
		return nil, fmt.Errorf("docker client: %w", err)
	}
	return &dockerOperator{cli: cli}, nil
}

func (o *dockerOperator) Enabled() bool { return true }

func dockerNetworkFor(in DeployInput) string {
	if in.AllowEgressHTTPS {
		return dockerWebNetwork()
	}
	return dockerInternalNetwork()
}

func dockerInternalNetwork() string {
	if v := strings.TrimSpace(os.Getenv(envDockerNetInternal)); v != "" {
		return v
	}
	return defaultDockerNetInternal
}

func dockerWebNetwork() string {
	if v := strings.TrimSpace(os.Getenv(envDockerNetWeb)); v != "" {
		return v
	}
	return defaultDockerNetWeb
}

func (o *dockerOperator) Deploy(ctx context.Context, in DeployInput) (DeployResult, error) {
	name := strings.TrimSpace(in.K8sName)
	if name == "" {
		return DeployResult{}, fmt.Errorf("container name required")
	}
	netName := dockerNetworkFor(in)
	if err := o.ensureNetwork(ctx, netName); err != nil {
		return DeployResult{}, err
	}

	runner := RunnerFor(in.RuntimeLanguage)
	mainSrc, err := EmbeddedRunner(in.RuntimeLanguage)
	if err != nil {
		return DeployResult{}, err
	}
	seed := in.SeedJSON
	if len(seed) == 0 {
		seed = []byte(fmt.Sprintf(`{"name":"","runtime_language":%q,"commands":[]}`, runner.Language))
	}

	appDir, cleanup, err := writeRunnerFiles(runner.Entrypoint, mainSrc, seed)
	if err != nil {
		return DeployResult{}, err
	}
	defer cleanup()

	_ = o.removeContainer(ctx, name)

	imageRef := strings.TrimSpace(in.Image)
	if imageRef == "" {
		imageRef = runner.Image
	}
	if err := o.pullImageIfMissing(ctx, imageRef); err != nil {
		return DeployResult{}, err
	}

	nanoCPU, err := dockerNanoCPUs(in.CPULimit)
	if err != nil {
		return DeployResult{}, err
	}
	memBytes, err := dockerMemoryBytes(in.MemoryLimit)
	if err != nil {
		return DeployResult{}, err
	}

	ttl := strings.TrimSpace(in.SnapshotTTLSec)
	if ttl == "" {
		ttl = "30"
	}
	publishKey := strings.TrimSpace(in.PublishKey)
	if publishKey == "" {
		publishKey = "dev-mcp-key"
	}

	port := nat.Port("8080/tcp")
	cfg := &container.Config{
		Image: imageRef,
		Env: []string{
			"PORT=8080",
			"GRATIA_MCP_SEED_FILE=/app/seed.json",
			"GRATIA_MCP_SANDBOX=" + in.SandboxName,
			"GRATIA_SNAPSHOT_URL=" + in.SnapshotURL,
			"GRATIA_SNAPSHOT_TTL_SEC=" + ttl,
			"GRATIA_MCP_PUBLISH_KEY=" + publishKey,
			"HOME=/tmp",
			"TMPDIR=/tmp",
		},
		Labels: map[string]string{
			labelSandbox:     "1",
			labelSandboxName: in.SandboxName,
		},
		ExposedPorts: nat.PortSet{port: struct{}{}},
		Cmd:          runner.Command,
	}
	host := &container.HostConfig{
		Mounts: []mount.Mount{
			{Type: mount.TypeBind, Source: appDir, Target: "/app", ReadOnly: true},
			{Type: mount.TypeTmpfs, Target: "/tmp"},
		},
		Resources: container.Resources{
			NanoCPUs: nanoCPU,
			Memory:   memBytes,
			PidsLimit: dockerInt64Ptr(256),
		},
		SecurityOpt: []string{"no-new-privileges:true"},
		RestartPolicy: container.RestartPolicy{Name: container.RestartPolicyUnlessStopped},
	}
	if nanoCPU > 0 {
		host.Resources.NanoCPUs = nanoCPU
	}

	resp, err := o.cli.ContainerCreate(ctx, cfg, host, &network.NetworkingConfig{
		EndpointsConfig: map[string]*network.EndpointSettings{
			netName: {},
		},
	}, nil, name)
	if err != nil {
		return DeployResult{}, fmt.Errorf("container create %s: %w", name, err)
	}
	if err := o.cli.ContainerStart(ctx, resp.ID, container.StartOptions{}); err != nil {
		return DeployResult{}, fmt.Errorf("container start %s: %w", name, err)
	}

	return DeployResult{
		K8sName:        name,
		InternalMCPURL: DockerMCPURL(name),
		DeploymentName: name,
		ServiceName:    name,
	}, nil
}

func dockerInt64Ptr(v int64) *int64 { return &v }

func writeRunnerFiles(entrypoint string, main []byte, seed []byte) (dir string, cleanup func(), err error) {
	dir, err = os.MkdirTemp("", "gratia-mcp-app-*")
	if err != nil {
		return "", func() {}, err
	}
	cleanup = func() { _ = os.RemoveAll(dir) }
	if err := os.WriteFile(filepath.Join(dir, entrypoint), main, 0o644); err != nil {
		cleanup()
		return "", func() {}, err
	}
	if err := os.WriteFile(filepath.Join(dir, "seed.json"), seed, 0o644); err != nil {
		cleanup()
		return "", func() {}, err
	}
	return dir, cleanup, nil
}

func (o *dockerOperator) ensureNetwork(ctx context.Context, name string) error {
	_, err := o.cli.NetworkInspect(ctx, name, network.InspectOptions{})
	if err == nil {
		return nil
	}
	return fmt.Errorf("docker network %q not found (create it in compose before deploy): %w", name, err)
}

func (o *dockerOperator) pullImageIfMissing(ctx context.Context, image string) error {
	_, _, err := o.cli.ImageInspectWithRaw(ctx, image)
	if err == nil {
		return nil
	}
	rc, err := o.cli.ImagePull(ctx, image, dockerimage.PullOptions{})
	if err != nil {
		return fmt.Errorf("pull image %s: %w", image, err)
	}
	defer rc.Close()
	_, _ = io.Copy(io.Discard, rc)
	return nil
}

func (o *dockerOperator) removeContainer(ctx context.Context, name string) error {
	c, err := o.cli.ContainerInspect(ctx, name)
	if err != nil {
		return nil
	}
	timeout := 10
	_ = o.cli.ContainerStop(ctx, c.ID, container.StopOptions{Timeout: &timeout})
	return o.cli.ContainerRemove(ctx, c.ID, container.RemoveOptions{Force: true})
}

func (o *dockerOperator) Stop(ctx context.Context, k8sName string) error {
	return o.stopContainer(ctx, k8sName)
}

func (o *dockerOperator) Scale(ctx context.Context, k8sName string, replicas int32) error {
	if replicas <= 0 {
		return o.stopContainer(ctx, k8sName)
	}
	if replicas != 1 {
		return fmt.Errorf("docker operator supports only 0 or 1 replica")
	}
	c, err := o.cli.ContainerInspect(ctx, k8sName)
	if err != nil {
		return fmt.Errorf("inspect %s: %w", k8sName, err)
	}
	if !c.State.Running {
		return o.cli.ContainerStart(ctx, c.ID, container.StartOptions{})
	}
	return nil
}

func (o *dockerOperator) stopContainer(ctx context.Context, name string) error {
	c, err := o.cli.ContainerInspect(ctx, name)
	if err != nil {
		return nil
	}
	timeout := 15
	return o.cli.ContainerStop(ctx, c.ID, container.StopOptions{Timeout: &timeout})
}

func (o *dockerOperator) GetReplicas(ctx context.Context, k8sName string) (int32, error) {
	c, err := o.cli.ContainerInspect(ctx, k8sName)
	if err != nil {
		return 0, nil
	}
	if c.State.Running {
		return 1, nil
	}
	return 0, nil
}

func (o *dockerOperator) Undeploy(ctx context.Context, k8sName string) error {
	return o.removeContainer(ctx, k8sName)
}

func (o *dockerOperator) Restart(ctx context.Context, k8sName string) error {
	timeout := 15
	return o.cli.ContainerRestart(ctx, k8sName, container.StopOptions{Timeout: &timeout})
}

func (o *dockerOperator) Logs(ctx context.Context, k8sName string, tail int64) (string, error) {
	if tail <= 0 {
		tail = 200
	}
	rc, err := o.cli.ContainerLogs(ctx, k8sName, container.LogsOptions{
		ShowStdout: true,
		ShowStderr: true,
		Tail:       strconv.FormatInt(tail, 10),
	})
	if err != nil {
		return "", err
	}
	defer rc.Close()
	b, err := io.ReadAll(rc)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

func (o *dockerOperator) RuntimeStats(ctx context.Context, k8sName string) (RuntimeStats, error) {
	out := RuntimeStats{K8sName: k8sName}
	c, err := o.cli.ContainerInspect(ctx, k8sName)
	if err != nil {
		return out, nil
	}
	if c.State.Running {
		out.PodsReady = 1
		out.PodsTotal = 1
	} else if c.State != nil {
		out.PodsTotal = 1
	}
	if c.HostConfig != nil {
		if c.HostConfig.NanoCPUs > 0 {
			out.CPULimitMillicores = c.HostConfig.NanoCPUs / 1_000_000
		}
		if c.HostConfig.Memory > 0 {
			out.MemoryLimitBytes = c.HostConfig.Memory
		}
	}
	stats, err := o.cli.ContainerStats(ctx, k8sName, false)
	if err != nil {
		return out, nil
	}
	defer stats.Body.Close()
	// Best-effort: docker stats stream one JSON frame; skip detailed parse for MVP.
	out.MetricsAvailable = false
	return out, nil
}

// ListSandboxContainers returns container names managed by this operator (for diagnostics).
func ListSandboxContainers(ctx context.Context, cli *client.Client) ([]string, error) {
	list, err := cli.ContainerList(ctx, container.ListOptions{
		Filters: filters.NewArgs(filters.Arg("label", labelSandbox+"=1")),
	})
	if err != nil {
		return nil, err
	}
	var names []string
	for _, c := range list {
		for _, n := range c.Names {
			names = append(names, strings.TrimPrefix(n, "/"))
		}
	}
	return names, nil
}
