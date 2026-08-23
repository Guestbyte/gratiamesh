package operator

import (
	"fmt"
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
			Language:      "go",
			Image:         "golang:1.25-alpine",
			Entrypoint:    "main.go",
			// ConfigMap mount is read-only; copy + compile once, then exec the binary.
			Command: []string{"sh", "-c",
				"mkdir -p /tmp/gratia-runner /tmp/gocache && " +
					"cp /app/main.go /tmp/gratia-runner/main.go && " +
					"printf 'module gratiarunner\\n\\ngo 1.25\\n' > /tmp/gratia-runner/go.mod && " +
					"cd /tmp/gratia-runner && GOCACHE=/tmp/gocache go build -o /tmp/gratia-runner/runner . && " +
					"exec /tmp/gratia-runner/runner"},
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
