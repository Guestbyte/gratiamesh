package operator

import (
	"fmt"
	"os"
	"strings"
)

// RunnerSpec describes how to run an MCP sandbox for a given language.
type RunnerSpec struct {
	Language      string
	Image         string
	Entrypoint    string
	Command       []string
	CPURequest    string
	CPULimit      string
	MemoryRequest string
	MemoryLimit   string
}

// NormalizeLanguage maps aliases to canonical runtime_language values.
func NormalizeLanguage(s string) string {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "node", "nodejs", "javascript", "js":
		return "nodejs"
	case "go", "golang":
		return "go"
	default:
		return "python"
	}
}

// RunnerFor returns image/command defaults for a sandbox language.
func RunnerFor(lang string) RunnerSpec {
	switch NormalizeLanguage(lang) {
	case "nodejs":
		return RunnerSpec{
			Language:      "nodejs",
			Image:         "node:22-alpine",
			Entrypoint:    "main.js",
			Command:       []string{"node", "/app/main.js"},
			CPURequest:    "50m",
			CPULimit:      "500m",
			MemoryRequest: "64Mi",
			MemoryLimit:   "256Mi",
		}
	case "go":
		return RunnerSpec{
			Language: "go",
			// Prebuilt runner binary in the image (see Dockerfile in this package).
			// Override with GRATIA_MCP_GO_IMAGE. Still needs the golang toolchain image
			// so per-command Execute() sources can `go build` into /tmp/gratia-cmd-cache.
			Image:         goMCPImage(),
			Entrypoint:    "main.go", // kept in ConfigMap for audit; not executed at runtime
			Command:       []string{"/usr/local/bin/gratia-mcp-runner"},
			CPURequest:    "100m",
			CPULimit:      "1",
			MemoryRequest: "256Mi",
			MemoryLimit:   "1Gi",
		}
	default:
		return RunnerSpec{
			Language:      "python",
			Image:         "python:3.12-alpine",
			Entrypoint:    "main.py",
			Command:       []string{"python", "/app/main.py"},
			CPURequest:    "50m",
			CPULimit:      "500m",
			MemoryRequest: "64Mi",
			MemoryLimit:   "256Mi",
		}
	}
}

// DefaultGoMCPImage is imported into local k3s via `make mcp-go-image`.
const DefaultGoMCPImage = "gratiamesh-mcp-go:local"

func goMCPImage() string {
	if v := strings.TrimSpace(os.Getenv("GRATIA_MCP_GO_IMAGE")); v != "" {
		return v
	}
	return DefaultGoMCPImage
}

// EmbeddedRunner returns the embedded MCP entrypoint source for a language.
func EmbeddedRunner(lang string) ([]byte, error) {
	var src []byte
	switch NormalizeLanguage(lang) {
	case "nodejs":
		src = embeddedRunnerNode
	case "go":
		src = embeddedRunnerGo
	default:
		src = embeddedRunnerPython
	}
	if len(src) == 0 {
		return nil, fmt.Errorf("embedded runner for %s is empty", NormalizeLanguage(lang))
	}
	return src, nil
}
