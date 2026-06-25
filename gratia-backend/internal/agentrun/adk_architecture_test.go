package agentrun

import (
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"strings"
	"testing"
)

// TestNoPrebuiltSupervisorImport guards against accidental re-introduction
// of the upstream-NOT-RECOMMENDED github.com/cloudwego/eino/adk/prebuilt/supervisor
// package. The GratiaMesh replacement is the ChatModelAgent + AgentTool
// pattern in adk_leaf.go + adk_router.go + adk_agent_tool.go.
func TestNoPrebuiltSupervisorImport(t *testing.T) {
	const forbidden = "cloudwego/eino/adk/prebuilt/supervisor"
	dirs := []string{"."}
	for _, dir := range dirs {
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatalf("ReadDir %s: %v", dir, err)
		}
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".go") {
				continue
			}
			path := dir + "/" + e.Name()
			fset := token.NewFileSet()
			f, err := parser.ParseFile(fset, path, func(f fs.FileInfo) bool { return false }, parser.ImportsOnly)
			if err != nil {
				continue
			}
			for _, imp := range f.Imports {
				if strings.Contains(imp.Path.Value, forbidden) {
					t.Errorf("%s imports forbidden package %s", path, imp.Path.Value)
				}
			}
		}
	}
}
