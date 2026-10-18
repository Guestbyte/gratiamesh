package agentmemory

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"
)

func dockerEnvToken() string {
	return strings.TrimSpace(os.Getenv("AI_MEMORY_ROOT_TOKEN"))
}

// ensureAgentCredential provisions ai-memory user + native aim_ key via docker exec (bare-host path).
func ensureAgentCredential(ctx context.Context, dockerContainer, principal string) (apiKey string, err error) {
	container := strings.TrimSpace(dockerContainer)
	if container == "" {
		container = strings.TrimSpace(os.Getenv("GRATIA_AI_MEMORY_DOCKER_CONTAINER"))
	}
	if container == "" {
		return "", fmt.Errorf("GRATIA_AI_MEMORY_DOCKER_CONTAINER is not set")
	}
	token := dockerEnvToken()
	if token == "" {
		return "", fmt.Errorf("AI_MEMORY_ROOT_TOKEN is not set on host")
	}
	principal = strings.TrimSpace(principal)
	if principal == "" {
		return "", fmt.Errorf("empty principal")
	}
	runCtx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()

	_, _ = dockerCLI(runCtx, container, token, "user", "add", "--username", principal)
	out, err := dockerCLI(runCtx, container, token, "api-key", "add", "--username", principal, "--label", "gratia")
	if err != nil {
		return "", fmt.Errorf("create api key: %w", err)
	}
	key := extractAIMKey(string(out))
	if key == "" {
		return "", fmt.Errorf("could not parse aim_ key from cli output")
	}
	return key, nil
}

func ensureMemoryProject(ctx context.Context, dockerContainer, workspace, project string) error {
	container := strings.TrimSpace(dockerContainer)
	if container == "" {
		container = strings.TrimSpace(os.Getenv("GRATIA_AI_MEMORY_DOCKER_CONTAINER"))
	}
	token := dockerEnvToken()
	if container == "" || token == "" {
		return fmt.Errorf("docker container or AI_MEMORY_ROOT_TOKEN missing")
	}
	_, err := dockerCLI(ctx, container, token, "write-page",
		"--workspace", workspace,
		"--project", project,
		"--path", "_gratia_provision.md",
		"--body", "GratiaMesh shared memory scope (auto-created).",
	)
	if err != nil {
		return err
	}
	_, _ = dockerCLI(ctx, container, token, "project", "access",
		"--workspace", workspace,
		"--project", project,
		"--mode", "restricted",
	)
	return nil
}

func grantProject(ctx context.Context, dockerContainer, principal, workspace, project, level string) error {
	container := strings.TrimSpace(dockerContainer)
	if container == "" {
		container = strings.TrimSpace(os.Getenv("GRATIA_AI_MEMORY_DOCKER_CONTAINER"))
	}
	token := dockerEnvToken()
	if container == "" || token == "" {
		return fmt.Errorf("docker container or AI_MEMORY_ROOT_TOKEN missing")
	}
	_, err := dockerCLI(ctx, container, token, "user", "grant",
		"--user", principal,
		"--workspace", workspace,
		"--project", project,
		"--level", level)
	return err
}

func dockerCLI(ctx context.Context, container, authToken string, args ...string) ([]byte, error) {
	cmdArgs := append([]string{"exec", "-e", "AI_MEMORY_AUTH_TOKEN=" + authToken, container, "ai-memory"}, args...)
	cmd := exec.CommandContext(ctx, "docker", cmdArgs...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return out, fmt.Errorf("%s: %s", strings.Join(args, " "), msg)
	}
	return out, nil
}

func extractAIMKey(text string) string {
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "aim_") {
			return line
		}
		for _, tok := range strings.Fields(line) {
			if strings.HasPrefix(tok, "aim_") {
				return strings.Trim(tok, `"',`)
			}
		}
	}
	return ""
}

func agentPrincipal(agentID string) string {
	return "agent-" + strings.ReplaceAll(agentID, "-", "")
}
