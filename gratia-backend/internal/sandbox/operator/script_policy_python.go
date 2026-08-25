package operator

import (
	"regexp"
	"strings"
	"unicode"
)

var (
	rePyFromImport = regexp.MustCompile(`(?m)^\s*from\s+([A-Za-z_][\w.]*)\s+import\b`)
	rePyImport     = regexp.MustCompile(`(?m)^\s*import\s+(.+)$`)
	rePyCall       = regexp.MustCompile(`\b([A-Za-z_][\w.]*)\s*\(`)
)

func validatePythonScriptPolicy(source string, policy ScriptPolicy) error {
	code := stripPythonNoise(source)
	mods := pythonImportedModules(code)
	deniedMods := pythonDeniedModules(policy)
	for _, m := range mods {
		root := strings.Split(m, ".")[0]
		if deniedMods[root] || deniedMods[m] {
			return policyForbids(policy, "import "+m)
		}
	}
	for _, call := range pythonCallNames(code) {
		if pythonDeniedCalls(policy)[call] {
			return policyForbids(policy, call+"(")
		}
	}
	return nil
}

func pythonDeniedModules(policy ScriptPolicy) map[string]bool {
	m := map[string]bool{
		"subprocess": true, "ctypes": true, "importlib": true,
		"pickle": true, "pty": true, "multiprocessing": true, "socket": true,
	}
	if policy == ScriptPolicyStrict {
		m["urllib"] = true
		m["http"] = true
		m["httpx"] = true
		m["aiohttp"] = true
		m["requests"] = true
	}
	return m
}

func pythonDeniedCalls(policy ScriptPolicy) map[string]bool {
	m := map[string]bool{
		"eval": true, "exec": true, "compile": true, "__import__": true,
		"os.system": true, "os.popen": true, "os.exec": true, "os.execl": true,
		"os.execv": true, "os.spawn": true, "os.spawnl": true, "os.spawnv": true,
	}
	_ = policy
	return m
}

func pythonImportedModules(code string) []string {
	var out []string
	seen := map[string]bool{}
	add := func(m string) {
		m = strings.TrimSpace(m)
		if m == "" || seen[m] {
			return
		}
		seen[m] = true
		out = append(out, m)
	}
	for _, m := range rePyFromImport.FindAllStringSubmatch(code, -1) {
		if len(m) > 1 {
			add(m[1])
		}
	}
	for _, m := range rePyImport.FindAllStringSubmatch(code, -1) {
		if len(m) < 2 {
			continue
		}
		for _, part := range strings.Split(m[1], ",") {
			part = strings.TrimSpace(part)
			if i := strings.Index(part, " as "); i >= 0 {
				part = strings.TrimSpace(part[:i])
			}
			// drop trailing comments already stripped; keep first token
			fields := strings.Fields(part)
			if len(fields) > 0 {
				add(fields[0])
			}
		}
	}
	return out
}

func pythonCallNames(code string) []string {
	var out []string
	seen := map[string]bool{}
	for _, m := range rePyCall.FindAllStringSubmatch(code, -1) {
		if len(m) < 2 {
			continue
		}
		name := m[1]
		if seen[name] {
			continue
		}
		seen[name] = true
		out = append(out, name)
	}
	return out
}

// stripPythonNoise removes comments and string literals so policy checks
// do not match tokens inside "empty" / docstrings.
func stripPythonNoise(src string) string {
	var b strings.Builder
	b.Grow(len(src))
	runes := []rune(src)
	i := 0
	for i < len(runes) {
		// line comment
		if runes[i] == '#' {
			for i < len(runes) && runes[i] != '\n' {
				i++
			}
			continue
		}
		// triple quotes
		if i+2 < len(runes) && (runes[i] == '"' || runes[i] == '\'') &&
			runes[i+1] == runes[i] && runes[i+2] == runes[i] {
			q := runes[i]
			i += 3
			for i+2 < len(runes) {
				if runes[i] == q && runes[i+1] == q && runes[i+2] == q {
					i += 3
					break
				}
				if runes[i] == '\\' && i+1 < len(runes) {
					i += 2
					continue
				}
				i++
			}
			b.WriteByte(' ')
			continue
		}
		// single/double string
		if runes[i] == '"' || runes[i] == '\'' {
			q := runes[i]
			i++
			for i < len(runes) {
				if runes[i] == '\\' && i+1 < len(runes) {
					i += 2
					continue
				}
				if runes[i] == q {
					i++
					break
				}
				if runes[i] == '\n' {
					break
				}
				i++
			}
			b.WriteByte(' ')
			continue
		}
		r := runes[i]
		if unicode.IsSpace(r) || unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' || r == '.' || r == ',' || r == '(' || r == ')' || r == ':' || r == '=' || r == '[' || r == ']' || r == '{' || r == '}' || r == '+' || r == '-' || r == '*' || r == '/' || r == '%' || r == '<' || r == '>' || r == '!' || r == '@' || r == '\n' {
			b.WriteRune(r)
		} else {
			b.WriteByte(' ')
		}
		i++
	}
	return b.String()
}
