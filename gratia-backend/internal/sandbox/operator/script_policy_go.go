package operator

import (
	"go/ast"
	"go/parser"
	"go/token"
	"strings"
)

func validateGoScriptPolicy(source string, policy ScriptPolicy) error {
	src := strings.TrimSpace(source)
	if src == "" {
		return nil
	}
	// Commands may be function-only; wrap so go/parser accepts them.
	parseSrc := src
	if !strings.Contains(src, "package ") {
		parseSrc = "package sandboxcmd\n" + src
	}
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "cmd.go", parseSrc, parser.SkipObjectResolution)
	if err != nil {
		return policyForbids(policy, "unparseable go source: "+err.Error())
	}

	deniedImports := map[string]bool{
		"os/exec": true, "syscall": true, "unsafe": true, "plugin": true,
	}
	if policy == ScriptPolicyStrict {
		deniedImports["net/http"] = true
		deniedImports["net"] = true
	}

	var found string
	ast.Inspect(file, func(n ast.Node) bool {
		if found != "" {
			return false
		}
		imp, ok := n.(*ast.ImportSpec)
		if !ok || imp.Path == nil {
			return true
		}
		path := strings.Trim(imp.Path.Value, `"`)
		if deniedImports[path] {
			found = `import "` + path + `"`
			return false
		}
		return true
	})
	if found != "" {
		return policyForbids(policy, found)
	}
	return nil
}
