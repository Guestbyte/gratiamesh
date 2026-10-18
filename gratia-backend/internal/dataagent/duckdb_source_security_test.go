package dataagent

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDuckDBExternalAccessDefaultsClosed(t *testing.T) {
	t.Setenv(duckDBExternalAccessEnv, "")
	if duckDBExternalAccessEnabled() {
		t.Fatal("external access must be disabled unless explicitly enabled")
	}
	t.Setenv(duckDBExternalAccessEnv, "TRUE")
	if !duckDBExternalAccessEnabled() {
		t.Fatal("explicit true must enable bootstrap source access")
	}
}

func TestResolveDuckDBSourcePathRequiresFileInsideRoot(t *testing.T) {
	root := t.TempDir()
	inside := filepath.Join(root, "data.csv")
	if err := os.WriteFile(inside, []byte("id\n1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := resolveDuckDBSourcePath("data.csv", root)
	if err != nil {
		t.Fatal(err)
	}
	want, err := filepath.EvalSymlinks(inside)
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Fatalf("path=%q want %q", got, want)
	}
}

func TestResolveDuckDBSourcePathRejectsTraversalAndSymlinkEscape(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	outsideFile := filepath.Join(outside, "secret.csv")
	if err := os.WriteFile(outsideFile, []byte("secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := resolveDuckDBSourcePath(outsideFile, root); err == nil {
		t.Fatal("expected outside path to be rejected")
	}
	link := filepath.Join(root, "escape.csv")
	if err := os.Symlink(outsideFile, link); err != nil {
		t.Fatal(err)
	}
	if _, err := resolveDuckDBSourcePath(link, root); err == nil {
		t.Fatal("expected symlink escape to be rejected")
	}
}

func TestResolveDuckDBSourcePathRejectsMissingRootAndNonRegularFile(t *testing.T) {
	if _, err := resolveDuckDBSourcePath("file.csv", ""); err == nil {
		t.Fatal("expected missing root to be rejected")
	}
	root := t.TempDir()
	if _, err := resolveDuckDBSourcePath(root, root); err == nil {
		t.Fatal("expected directory source to be rejected")
	}
}
