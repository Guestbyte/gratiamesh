package operator

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestBundleDirForContainer(t *testing.T) {
	root := t.TempDir()
	t.Setenv(envDockerBundleRoot, root)
	dir, err := bundleDirForContainer("gratiamesh-mcp-demo")
	require.NoError(t, err)
	require.Equal(t, filepath.Join(root, "gratiamesh-mcp-demo"), dir)
}

func TestWriteRunnerBundle(t *testing.T) {
	root := t.TempDir()
	t.Setenv(envDockerBundleRoot, root)
	dir, err := writeRunnerBundle("gratiamesh-mcp-x", "main.py", []byte("print(1)"), []byte("{}"))
	require.NoError(t, err)
	require.Equal(t, filepath.Join(root, "gratiamesh-mcp-x"), dir)
	require.FileExists(t, filepath.Join(dir, "main.py"))
	require.FileExists(t, filepath.Join(dir, "seed.json"))
}

func TestBundleDirRejectsUnsafeName(t *testing.T) {
	t.Setenv(envDockerBundleRoot, os.TempDir())
	_, err := bundleDirForContainer("../escape")
	require.Error(t, err)
}
