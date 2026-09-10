package knowledgesvc

import (
	"os"
	"path/filepath"
	"testing"
)

func TestListGitSyncableFiles_skipsGitDir(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".git", "objects"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "README.md"), []byte("# hi"), 0o644); err != nil {
		t.Fatal(err)
	}
	files, err := ListGitSyncableFiles(root, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 1 || files[0].RelPath != "README.md" {
		t.Fatalf("got %+v", files)
	}
}

func TestListGitSyncableFiles_pathPrefix(t *testing.T) {
	root := t.TempDir()
	docs := filepath.Join(root, "docs", "api")
	if err := os.MkdirAll(docs, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(docs, "guide.md"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "root.txt"), []byte("y"), 0o644); err != nil {
		t.Fatal(err)
	}
	files, err := ListGitSyncableFiles(root, "docs/")
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 1 || files[0].RelPath != "docs/api/guide.md" {
		t.Fatalf("got %+v", files)
	}
}

func TestValidateGitRepoConfig_rejectsEmpty(t *testing.T) {
	_, err := ValidateGitRepoConfig(GitRepoConfig{})
	if err == nil {
		t.Fatal("expected error")
	}
}
