package workspace

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"gratia/internal/db"
	"gratia/internal/sandbox/operator"
	"gratia/internal/storage"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

func TestNormalizeToolPath(t *testing.T) {
	for _, tc := range []struct {
		in, target, want, wantTarget string
		read                         bool
	}{
		{"/workspace/foo.xlsx", "workspace", "foo.xlsx", "workspace", false},
		{"/workspace/foo.xlsx", "data", "foo.xlsx", "workspace", true},
		{"/workspace", "workspace", ".", "workspace", false},
		{"/workspace", "data", ".", "workspace", true},
		{"/workspace/", "workspace", ".", "workspace", true},
		{"/data/attachments/a.csv", "workspace", "attachments/a.csv", "data", true},
		{"/data", "workspace", ".", "data", true},
		{"/data/", "workspace", ".", "data", true},
		{"foo.xlsx", "workspace", "foo.xlsx", "workspace", false},
		{"./reports/foo.xlsx", "workspace", "reports/foo.xlsx", "workspace", false},
		{"attachments/a.csv", "data", "attachments/a.csv", "data", true},
		{"workspace/foo.xlsx", "workspace", "workspace/foo.xlsx", "workspace", false},
	} {
		got, target, err := normalizeToolPath(tc.in, tc.target, tc.read, true)
		if err != nil || got != tc.want || target != tc.wantTarget {
			t.Errorf("normalize(%q, %q) = %q, %q, %v; want %q, %q", tc.in, tc.target, got, target, err, tc.want, tc.wantTarget)
		}
	}

	tools := BuildTools(&Manager{}, db.GratiaAgent{})
	for _, tool := range tools {
		if tool.Name == ToolExec {
			continue
		}
		bad := []string{"/etc/passwd", "/root/secret", "/tmp/a", "../escape", "/workspace/../etc/passwd",
			"/workspace/a/../b", "/workspace//etc/passwd", "//etc/passwd", "/workspace-other/a",
			"/database/a", "/workspace/..\\escape", "/workspace/a\x00b", ""}
		if tool.Name == ToolWriteFile || tool.Name == ToolPublishArtifact {
			bad = append(bad, "/data/attachments/a.csv", "/data")
		} else {
			bad = append(bad, "/data/../etc/passwd")
		}
		for _, p := range bad {
			if p == "" && tool.Name == ToolListFiles {
				continue
			}
			raw, _ := json.Marshal(map[string]string{"path": p, "content": "x"})
			if _, err := tool.Run(context.Background(), raw); err == nil {
				t.Errorf("%s accepted %q", tool.Name, p)
			} else if strings.Contains(err.Error(), "active internal chat session") {
				t.Errorf("%s did not reject path %q before starting: %v", tool.Name, p, err)
			}
		}
	}
}

type artifactRow func(...any) error

func (f artifactRow) Scan(dest ...any) error { return f(dest...) }

func scanArtifact(a db.GratiaAgentSandboxArtifact, dest []any) error {
	values := []any{a.ID, a.SandboxSessionID, a.ChatSessionID, a.UserID, a.RunID, a.ToolCallID, a.MessageID,
		a.FileName, a.Version, a.ContentType, a.SizeBytes, a.Sha256, a.StorageKey, a.Sources, a.CreatedAt, a.ExpiresAt}
	for i, v := range values {
		reflect.ValueOf(dest[i]).Elem().Set(reflect.ValueOf(v))
	}
	return nil
}

type artifactRows struct {
	pgx.Rows
	items []db.GratiaAgentSandboxArtifact
	i     int
}

func (r *artifactRows) Next() bool             { r.i++; return r.i <= len(r.items) }
func (r *artifactRows) Scan(dest ...any) error { return scanArtifact(r.items[r.i-1], dest) }
func (r *artifactRows) Close()                 {}
func (r *artifactRows) Err() error             { return nil }

type artifactDB struct {
	db.DBTX
	items []db.GratiaAgentSandboxArtifact
}

func (f *artifactDB) Query(_ context.Context, sql string, args ...any) (pgx.Rows, error) {
	if !strings.Contains(sql, "ListAgentSandboxArtifactsByChat") {
		return nil, fmt.Errorf("unexpected query: %s", sql)
	}
	return &artifactRows{items: f.items}, nil
}

func (f *artifactDB) QueryRow(_ context.Context, sql string, args ...any) pgx.Row {
	switch {
	case strings.Contains(sql, "GetAgentSandboxArtifactByRunToolCall"):
		for _, a := range f.items {
			if a.RunID == args[0].(uuid.UUID) && a.ToolCallID == args[1].(string) {
				return artifactRow(func(dest ...any) error { return scanArtifact(a, dest) })
			}
		}
		return artifactRow(func(...any) error { return pgx.ErrNoRows })
	case strings.Contains(sql, "TotalAgentSandboxArtifactsBytes"):
		return artifactRow(func(dest ...any) error { *dest[0].(*int64) = 0; return nil })
	case strings.Contains(sql, "NextAgentSandboxArtifactVersion"):
		var next int32 = 1
		for _, a := range f.items {
			if a.FileName == args[1].(string) && a.Version >= next {
				next = a.Version + 1
			}
		}
		return artifactRow(func(dest ...any) error { *dest[0].(*int32) = next; return nil })
	case strings.Contains(sql, "CreateAgentSandboxArtifact"):
		a := db.GratiaAgentSandboxArtifact{
			ID: uuid.New(), SandboxSessionID: args[0].(uuid.NullUUID), ChatSessionID: args[1].(uuid.UUID),
			UserID: args[2].(uuid.UUID), RunID: args[3].(uuid.UUID), ToolCallID: args[4].(string),
			FileName: args[5].(string), Version: args[6].(int32), ContentType: args[7].(string),
			SizeBytes: args[8].(int64), Sha256: args[9].(string), StorageKey: args[10].(string),
			Sources: args[11].([]byte), ExpiresAt: pgtype.Timestamptz{Time: time.Now().Add(time.Hour), Valid: true},
		}
		f.items = append(f.items, a)
		return artifactRow(func(dest ...any) error { return scanArtifact(a, dest) })
	case strings.Contains(sql, "InsertAuditEvent"):
		return artifactRow(func(...any) error { return nil })
	default:
		return artifactRow(func(...any) error { return fmt.Errorf("unexpected query: %s", sql) })
	}
}

type artifactRuntime struct {
	operator.WorkspaceRuntime
	content string
}

func (r *artifactRuntime) GetFile(_ context.Context, _, target, p string, _ int64) ([]byte, error) {
	if target != "workspace" {
		return nil, fmt.Errorf("unexpected target %s", target)
	}
	if _, err := operator.ValidateWorkspaceRelPath(p); err != nil {
		return nil, err
	}
	return []byte(r.content), nil
}

type artifactStore struct {
	storage.Store
	puts int
}

func (s *artifactStore) Enabled() bool { return true }
func (s *artifactStore) Put(context.Context, string, string, []byte) error {
	s.puts++
	return nil
}

func TestPublishArtifactIdempotentBySHA256(t *testing.T) {
	ctx := context.Background()
	f := &artifactDB{}
	rt := &artifactRuntime{content: "first"}
	st := &artifactStore{}
	prev := storage.Default()
	storage.SetDefault(st)
	t.Cleanup(func() { storage.SetDefault(prev) })
	sess := db.GratiaAgentSandboxSession{ID: uuid.New(), ChatSessionID: uuid.New(), UserID: uuid.New()}
	run := uuid.New()

	publish := func(p, name string, wantVersion int32, wantAlready bool) db.GratiaAgentSandboxArtifact {
		t.Helper()
		a, already, err := PublishArtifact(ctx, db.New(f), rt, sess, DefaultGlobalSettings(), run, uuid.NewString(), p, name)
		if err != nil {
			t.Fatal(err)
		}
		if a.Version != wantVersion || already != wantAlready {
			t.Fatalf("got version=%d already=%v; want version=%d already=%v", a.Version, already, wantVersion, wantAlready)
		}
		return a
	}
	first := publish("foo.csv", "", 1, false)
	again := publish("foo.csv", "", 1, true)
	if again.ID != first.ID || st.puts != 1 {
		t.Fatalf("duplicate publication created another artifact: puts=%d", st.puts)
	}
	publish("foo.csv", "other.csv", 1, false)
	rt.content = "second"
	publish("foo.csv", "", 2, false)
	rt.content = "first"
	publish("foo.csv", "", 3, false)

	f.items[len(f.items)-1].ExpiresAt.Time = time.Now().Add(-time.Hour)
	publish("foo.csv", "", 4, false)

	sess.ID = uuid.New()
	publish("foo.csv", "", 5, false)
	if st.puts != 6 {
		t.Fatalf("unexpected storage writes: %d", st.puts)
	}
}
