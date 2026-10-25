package operator

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestWriteRunnerBundle_pythonNodeGo(t *testing.T) {
	root := t.TempDir()
	t.Setenv(envDockerBundleRoot, root)

	cases := []struct {
		name      string
		lang      string
		container string
	}{
		{"python", "python", "gratiamesh-mcp-poc-py"},
		{"nodejs", "nodejs", "gratiamesh-mcp-poc-node"},
		{"go", "go", "gratiamesh-mcp-poc-go"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			runner := RunnerFor(tc.lang)
			mainSrc, err := EmbeddedRunner(tc.lang)
			require.NoError(t, err)
			require.NotEmpty(t, mainSrc)
			seed := []byte(`{"name":"x","runtime_language":"` + tc.lang + `","commands":[]}`)
			dir, err := writeRunnerBundle(tc.container, runner.Entrypoint, mainSrc, seed)
			require.NoError(t, err)
			require.FileExists(t, filepath.Join(dir, runner.Entrypoint))
			require.FileExists(t, filepath.Join(dir, "seed.json"))
			require.Equal(t, runner.Image, RunnerFor(tc.lang).Image)
			if tc.lang == "go" {
				require.Equal(t, "main.go", runner.Entrypoint)
			}
			if tc.lang == "nodejs" {
				require.Equal(t, "main.js", runner.Entrypoint)
			}
		})
	}
}

func TestRunnerForNodeAndGoImages(t *testing.T) {
	t.Setenv("GRATIA_MCP_GO_IMAGE", "example/mcp-go:tag")
	node := RunnerFor("nodejs")
	require.Equal(t, "node:22-alpine", node.Image)
	require.Equal(t, []string{"node", "/app/main.js"}, node.Command)
	goR := RunnerFor("go")
	require.Equal(t, "example/mcp-go:tag", goR.Image)
	require.Equal(t, "/usr/local/bin/gratia-mcp-runner", goR.Command[0])
	require.Equal(t, "1Gi", goR.MemoryLimit)
}
