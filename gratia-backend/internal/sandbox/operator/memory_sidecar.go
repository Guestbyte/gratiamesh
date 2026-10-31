package operator

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/mount"
	"github.com/docker/docker/api/types/network"
	"github.com/docker/go-connections/nat"
)

const (
	defaultAIMemoryContainer = "gratiamesh-ai-memory"
	defaultAIMemoryImage     = "akitaonrails/ai-memory:2.6.0@sha256:058d9f149d9a8213d993b63cd6baf4805428fcdefa61303b364d7a093abb76fb"
)

func aiMemoryContainerName() string {
	if v := strings.TrimSpace(os.Getenv("GRATIA_AI_MEMORY_DOCKER_CONTAINER")); v != "" {
		return v
	}
	return defaultAIMemoryContainer
}

func aiMemoryImageRef() string {
	if v := strings.TrimSpace(os.Getenv("GRATIA_AI_MEMORY_IMAGE")); v != "" {
		return v
	}
	return defaultAIMemoryImage
}

func aiMemoryDockerNetwork() string {
	if v := strings.TrimSpace(os.Getenv("GRATIA_AI_MEMORY_DOCKER_NETWORK")); v != "" {
		return v
	}
	return "gratiamesh_data"
}

func aiMemoryVolumeName() string {
	if v := strings.TrimSpace(os.Getenv("GRATIA_AI_MEMORY_DOCKER_VOLUME")); v != "" {
		return v
	}
	return "gratiamesh_ai_memory"
}

// EnsureAIMemorySidecar starts an existing ai-memory container or creates one on the Docker host.
func (o *dockerOperator) EnsureAIMemorySidecar(ctx context.Context) error {
	name := aiMemoryContainerName()
	c, err := o.cli.ContainerInspect(ctx, name)
	if err == nil {
		if c.State.Running {
			return nil
		}
		return o.cli.ContainerStart(ctx, c.ID, container.StartOptions{})
	}
	if err := o.pullImageIfMissing(ctx, aiMemoryImageRef()); err != nil {
		return err
	}
	token := strings.TrimSpace(os.Getenv("AI_MEMORY_ROOT_TOKEN"))
	if token == "" {
		return fmt.Errorf("AI_MEMORY_ROOT_TOKEN is not set on operator host")
	}
	pepper := strings.TrimSpace(os.Getenv("AI_MEMORY_TOKEN_PEPPER"))
	if pepper == "" {
		return fmt.Errorf("AI_MEMORY_TOKEN_PEPPER is not set on operator host")
	}
	netName := aiMemoryDockerNetwork()
	if err := o.ensureNetwork(ctx, netName); err != nil {
		return err
	}
	port, err := nat.NewPort("tcp", "49374")
	if err != nil {
		return err
	}
	embed := strings.TrimSpace(os.Getenv("AI_MEMORY_EMBEDDING_PROVIDER"))
	if embed == "" {
		embed = "none"
	}
	hostCfg := &container.HostConfig{
		Mounts: []mount.Mount{
			{Type: mount.TypeVolume, Source: aiMemoryVolumeName(), Target: "/data"},
		},
		Tmpfs: map[string]string{"/tmp": "rw"},
		Resources: container.Resources{
			Memory:   256 * 1024 * 1024,
			NanoCPUs: 500_000_000,
		},
		RestartPolicy: container.RestartPolicy{Name: "unless-stopped"},
		PortBindings: nat.PortMap{
			port: []nat.PortBinding{{HostIP: "127.0.0.1", HostPort: "49374"}},
		},
	}
	cfg := &container.Config{
		Image: aiMemoryImageRef(),
		Cmd:   []string{"serve", "--transport", "http", "--bind", "0.0.0.0:49374", "--enable-web"},
		Env: []string{
			"AI_MEMORY_AUTH_TOKEN=" + token,
			"AI_MEMORY_AUTH__TOKEN_PEPPER=" + pepper,
			"AI_MEMORY_AUTH__NEW_PROJECTS_RESTRICTED=true",
			"AI_MEMORY_ALLOWED_HOSTS=ai-memory,gratiamesh-ai-memory,localhost,127.0.0.1,memory.gratiamesh.local",
			"AI_MEMORY_EMBEDDING_PROVIDER=" + embed,
			"AI_MEMORY_BACKUP_DIR=/data/backups",
			"RUST_LOG=ai_memory=info,ai_memory_mcp=info",
		},
		ExposedPorts: nat.PortSet{port: struct{}{}},
	}
	resp, err := o.cli.ContainerCreate(ctx, cfg, hostCfg, &network.NetworkingConfig{
		EndpointsConfig: map[string]*network.EndpointSettings{
			netName: {Aliases: []string{"ai-memory"}},
		},
	}, nil, name)
	if err != nil {
		return fmt.Errorf("create %s: %w", name, err)
	}
	return o.cli.ContainerStart(ctx, resp.ID, container.StartOptions{})
}

// EnsureAIMemorySidecar connects to the local Docker engine and ensures ai-memory is running.
func EnsureAIMemorySidecar(ctx context.Context) error {
	op, err := NewDockerOperatorFromEnv()
	if err != nil {
		return err
	}
	d, ok := op.(*dockerOperator)
	if !ok {
		return fmt.Errorf("memory sidecar ensure requires docker operator")
	}
	return d.EnsureAIMemorySidecar(ctx)
}
