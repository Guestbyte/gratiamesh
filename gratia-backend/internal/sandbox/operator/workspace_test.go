package operator

import (
	"archive/tar"
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestValidateWorkspaceRelPath(t *testing.T) {
	okCases := []string{"report.xlsx", "out/chart.png", "./sub/a.csv"}
	for _, c := range okCases {
		if _, err := ValidateWorkspaceRelPath(c); err != nil {
			t.Errorf("expected ok for %q, got %v", c, err)
		}
	}
	badCases := []string{"", ".", "..", "../etc/passwd", "/etc/passwd", "a/../../b", "bad\x00name"}
	for _, c := range badCases {
		if _, err := ValidateWorkspaceRelPath(c); err == nil {
			t.Errorf("expected error for %q", c)
		}
	}
}

func TestValidateWorkDir(t *testing.T) {
	got, err := ValidateWorkDir("")
	if err != nil || got != "/workspace" {
		t.Fatalf("empty workdir: got %q err %v", got, err)
	}
	got, err = ValidateWorkDir("sub/dir")
	if err != nil || got != "/workspace/sub/dir" {
		t.Fatalf("relative workdir: got %q err %v", got, err)
	}
	for _, bad := range []string{"/data", "/etc", "/workspace/../data", "/tmp"} {
		if _, err := ValidateWorkDir(bad); err == nil {
			t.Errorf("expected error for workdir %q", bad)
		}
	}
}

func TestTarRoundTripAndSecurity(t *testing.T) {
	archive, err := BuildTarArchive([]WorkspaceFile{{Path: "out/hello.txt", Content: []byte("hola")}})
	if err != nil {
		t.Fatalf("BuildTarArchive: %v", err)
	}
	data, err := ExtractSingleFileFromTar(bytes.NewReader(archive), 1024)
	if err != nil || string(data) != "hola" {
		t.Fatalf("ExtractSingleFileFromTar: got %q err %v", string(data), err)
	}
	// Reject oversize
	if _, err := ExtractSingleFileFromTar(bytes.NewReader(archive), 2); err == nil {
		t.Fatalf("expected oversize error")
	}
	// Reject symlink
	var symBuf bytes.Buffer
	tw := tar.NewWriter(&symBuf)
	_ = tw.WriteHeader(&tar.Header{Name: "link", Typeflag: tar.TypeSymlink, Linkname: "/etc/passwd"})
	_ = tw.Close()
	if _, err := ExtractSingleFileFromTar(&symBuf, 1024); err == nil || !strings.Contains(err.Error(), "regular") {
		t.Fatalf("expected symlink rejection, got %v", err)
	}
}

func TestClearDirNoFollow(t *testing.T) {
	tmp := t.TempDir()
	outside := filepath.Join(tmp, "outside")
	slot := filepath.Join(tmp, "slot")
	_ = os.MkdirAll(outside, 0o755)
	_ = os.MkdirAll(slot, 0o755)
	secret := filepath.Join(outside, "keep.txt")
	_ = os.WriteFile(secret, []byte("safe"), 0o644)
	_ = os.Symlink(outside, filepath.Join(slot, "escape"))
	_ = os.WriteFile(filepath.Join(slot, "file.txt"), []byte("del"), 0o644)

	if err := clearDirNoFollow(slot); err != nil {
		t.Fatalf("clearDirNoFollow: %v", err)
	}
	if _, err := os.Stat(secret); err != nil {
		t.Fatalf("symlink target was touched: %v", err)
	}
	entries, _ := os.ReadDir(slot)
	if len(entries) != 0 {
		t.Fatalf("expected empty slot dir, got %d", len(entries))
	}
}
