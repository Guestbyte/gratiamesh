package handlers

import (
	"encoding/json"
	"testing"
	"time"
)

func TestAppendSandboxCommandSourceVersion_archivesAndCaps(t *testing.T) {
	now := time.Date(2026, 8, 24, 12, 0, 0, 0, time.UTC)
	hist := appendSandboxCommandSourceVersion(nil, "code-v1", "code-v2", now)
	var got []sandboxCommandSourceVersion
	if err := json.Unmarshal(hist, &got); err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Version != 1 || got[0].SourceCode != "code-v1" {
		t.Fatalf("unexpected first archive: %+v", got)
	}

	hist = appendSandboxCommandSourceVersion(hist, "code-v2", "code-v3", now.Add(time.Hour))
	hist = appendSandboxCommandSourceVersion(hist, "code-v3", "code-v4", now.Add(2*time.Hour))
	hist = appendSandboxCommandSourceVersion(hist, "code-v4", "code-v5", now.Add(3*time.Hour))
	if err := json.Unmarshal(hist, &got); err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 {
		t.Fatalf("want 3 versions, got %d", len(got))
	}
	if got[0].Version != 4 || got[0].SourceCode != "code-v4" {
		t.Fatalf("newest should be source-history v4: %+v", got[0])
	}
	if got[2].Version != 2 {
		t.Fatalf("oldest kept should be source-history v2: %+v", got[2])
	}
}

func TestAppendSandboxCommandSourceVersion_firstArchiveIsVersionOne(t *testing.T) {
	// Row version may already be high from metadata-only saves; source history still starts at 1.
	now := time.Date(2026, 8, 24, 12, 0, 0, 0, time.UTC)
	hist := appendSandboxCommandSourceVersion(nil, "initial", "changed", now)
	var got []sandboxCommandSourceVersion
	if err := json.Unmarshal(hist, &got); err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Version != 1 {
		t.Fatalf("first source archive must be version 1, got %+v", got)
	}
}

func TestAppendSandboxCommandSourceVersion_unchangedKeepsHistory(t *testing.T) {
	now := time.Date(2026, 8, 24, 12, 0, 0, 0, time.UTC)
	hist := appendSandboxCommandSourceVersion(nil, "same", "next", now)
	unchanged := appendSandboxCommandSourceVersion(hist, "next", "next", now.Add(time.Hour))
	if string(unchanged) != string(hist) {
		t.Fatalf("unchanged source should keep history intact")
	}
}
