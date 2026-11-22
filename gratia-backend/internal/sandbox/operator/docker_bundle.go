package operator

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const envDockerBundleRoot = "GRATIA_MCP_DOCKER_BUNDLE_ROOT"

// dockerBundleRoot is the host path used for bind-mounting runner files into MCP containers.
// The sandbox-operator service must mount this same path (see deploy/compose docker-compose.yml).
func dockerBundleRoot() string {
	if v := strings.TrimSpace(os.Getenv(envDockerBundleRoot)); v != "" {
		return v
	}
	return "/var/lib/gratiamesh/mcp-bundles"
}

func bundleDirForContainer(containerName string) (string, error) {
	name := strings.TrimSpace(containerName)
	if name == "" {
		return "", fmt.Errorf("container name required")
	}
	if strings.Contains(name, "..") || strings.ContainsAny(name, `/\`) {
		return "", fmt.Errorf("invalid container name for bundle path")
	}
	return filepath.Join(dockerBundleRoot(), name), nil
}

func writeRunnerBundle(containerName, entrypoint string, main []byte, seed []byte) (dir string, err error) {
	dir, err = bundleDirForContainer(containerName)
	if err != nil {
		return "", err
	}
	if err := os.RemoveAll(dir); err != nil {
		return "", fmt.Errorf("reset bundle dir: %w", err)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("mkdir bundle dir: %w", err)
	}
	if err := os.WriteFile(filepath.Join(dir, entrypoint), main, 0o644); err != nil {
		_ = os.RemoveAll(dir)
		return "", err
	}
	if err := os.WriteFile(filepath.Join(dir, "seed.json"), seed, 0o644); err != nil {
		_ = os.RemoveAll(dir)
		return "", err
	}
	if entrypoint == "main.py" {
		if err := os.WriteFile(filepath.Join(dir, "gratia_client.py"), EmbeddedGratiaClient(), 0o644); err != nil {
			_ = os.RemoveAll(dir)
			return "", err
		}
	}
	return dir, nil
}

func removeRunnerBundle(containerName string) {
	dir, err := bundleDirForContainer(containerName)
	if err != nil {
		return
	}
	_ = os.RemoveAll(dir)
}
