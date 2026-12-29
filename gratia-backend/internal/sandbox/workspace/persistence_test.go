package workspace

import (
	"bytes"
	"context"
	"errors"
	"testing"

	"gratia/internal/sandbox/operator"
)

func TestValidateConfig_LifecyclePersistent(t *testing.T) {
	gs := DefaultGlobalSettings()
	cfg := Config{Enabled: true, Lifecycle: LifecyclePersistent, Network: NetworkConfig{Mode: NetworkModeNone}}
	if err := ValidateConfig(&cfg, gs); err != nil {
		t.Fatalf("expected persistent lifecycle to be valid, got: %v", err)
	}
	if !ExpandsPermissions(Config{Enabled: true, Lifecycle: LifecycleConversation}, cfg) {
		t.Fatal("expected conversation -> persistent to count as expanding permissions")
	}
	bad := Config{Enabled: true, Lifecycle: "team_shared"}
	if err := ValidateConfig(&bad, gs); err == nil {
		t.Fatal("expected unsupported lifecycle to fail validation")
	}
}

func TestPersistence_DockerOnlyGuard(t *testing.T) {
	// Non-Docker runtimes must reject persistent workspace snapshots with ErrPersistenceDockerOnly.
	var k8sStub operator.WorkspaceRuntime = &stubRuntime{name: "kubernetes"}
	if _, err := k8sStub.ExportWorkspaceTar(context.Background(), "pod-1", 1024); !errors.Is(err, operator.ErrPersistenceDockerOnly) {
		t.Fatalf("expected ErrPersistenceDockerOnly, got %v", err)
	}
	if err := k8sStub.ImportWorkspaceTar(context.Background(), "pod-1", []byte("abc")); !errors.Is(err, operator.ErrPersistenceDockerOnly) {
		t.Fatalf("expected ErrPersistenceDockerOnly, got %v", err)
	}
}

func TestPersistence_ExportSizeLimit(t *testing.T) {
	rt := &stubRuntime{name: "docker", exported: bytes.Repeat([]byte("x"), 2048)}
	if _, err := rt.ExportWorkspaceTar(context.Background(), "c1", 1024); !errors.Is(err, operator.ErrSnapshotTooLarge) {
		t.Fatalf("expected ErrSnapshotTooLarge, got %v", err)
	}
	data, err := rt.ExportWorkspaceTar(context.Background(), "c1", 4096)
	if err != nil || len(data) != 2048 {
		t.Fatalf("expected 2048 bytes export, got len=%d err=%v", len(data), err)
	}
	if err := rt.ImportWorkspaceTar(context.Background(), "c2", data); err != nil {
		t.Fatalf("import failed: %v", err)
	}
	if !bytes.Equal(rt.imported, data) {
		t.Fatal("imported bytes do not match exported bytes")
	}
}

type stubRuntime struct {
	name     string
	exported []byte
	imported []byte
}

func (s *stubRuntime) Enabled() bool       { return true }
func (s *stubRuntime) RuntimeName() string { return s.name }
func (s *stubRuntime) Create(context.Context, operator.WorkspaceCreateInput) (string, error) {
	return "rt-1", nil
}
func (s *stubRuntime) Exec(context.Context, operator.WorkspaceExecInput) (operator.WorkspaceExecResult, error) {
	return operator.WorkspaceExecResult{}, nil
}
func (s *stubRuntime) CancelExec(context.Context, string, string) error              { return nil }
func (s *stubRuntime) PutFiles(context.Context, operator.WorkspacePutFilesInput) error { return nil }
func (s *stubRuntime) GetFile(context.Context, string, string, string, int64) ([]byte, error) {
	return nil, nil
}
func (s *stubRuntime) ListFiles(context.Context, string, string, string) ([]operator.WorkspaceFileEntry, error) {
	return nil, nil
}
func (s *stubRuntime) Delete(context.Context, string, int) error             { return nil }
func (s *stubRuntime) List(context.Context) ([]operator.WorkspaceInfo, error) { return nil, nil }
func (s *stubRuntime) ExportWorkspaceTar(_ context.Context, _ string, maxBytes int64) ([]byte, error) {
	if s.name != "docker" {
		return nil, operator.ErrPersistenceDockerOnly
	}
	if int64(len(s.exported)) > maxBytes {
		return nil, operator.ErrSnapshotTooLarge
	}
	return s.exported, nil
}
func (s *stubRuntime) ImportWorkspaceTar(_ context.Context, _ string, tarGz []byte) error {
	if s.name != "docker" {
		return operator.ErrPersistenceDockerOnly
	}
	s.imported = append([]byte(nil), tarGz...)
	return nil
}

func (s *stubRuntime) Stats(context.Context, string) (operator.WorkspaceStats, error) {
	return operator.WorkspaceStats{}, nil
}
