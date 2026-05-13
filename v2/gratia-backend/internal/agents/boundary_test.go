package agents_test

import (
	"encoding/json"
	"os/exec"
	"strings"
	"testing"
)

type pkgInfo struct {
	ImportPath string   `json:"ImportPath"`
	Imports    []string `json:"Imports"`
}

func TestBoundaryAgentsNoPersistence(t *testing.T) {
	cmd := exec.Command("go", "list", "-json", "./internal/agents/...")
	cmd.Dir = "../.."
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("go list failed: %v\n%s", err, out)
	}

	forbidden := []string{
		"gratia/internal/db",
		"gratia/internal/repository",
	}

	decoder := json.NewDecoder(strings.NewReader(string(out)))
	for decoder.More() {
		var p pkgInfo
		if err := decoder.Decode(&p); err != nil {
			t.Fatalf("decode failed: %v", err)
		}
		// memory subpackage is allowed to import db (business-layer store per D16)
		if strings.Contains(p.ImportPath, "internal/agents/memory") {
			continue
		}
		for _, imp := range p.Imports {
			for _, f := range forbidden {
				if imp == f {
					t.Fatalf("BREACH: %s imports forbidden package %q directly", p.ImportPath, f)
				}
			}
		}
	}
}
