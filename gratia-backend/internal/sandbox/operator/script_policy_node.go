package operator

import (
	"regexp"
	"strings"
)

var (
	reNodeRequire = regexp.MustCompile(`\brequire\s*\(\s*['"]([^'"]+)['"]\s*\)`)
	reNodeImport  = regexp.MustCompile(`(?m)from\s+['"]([^'"]+)['"]`)
	reNodeEval    = regexp.MustCompile(`\b(eval|Function)\s*\(`)
	reNodeFetch   = regexp.MustCompile(`\bfetch\s*\(`)
)

func validateNodeScriptPolicy(source string, policy ScriptPolicy) error {
	// Keep string literals: require('x') puts the module name inside quotes.
	code := stripJSComments(source)
	deniedMods := nodeDeniedModules(policy)
	for _, m := range reNodeRequire.FindAllStringSubmatch(code, -1) {
		if len(m) > 1 && deniedMods[m[1]] {
			return policyForbids(policy, "require('"+m[1]+"')")
		}
	}
	for _, m := range reNodeImport.FindAllStringSubmatch(code, -1) {
		if len(m) > 1 && deniedMods[m[1]] {
			return policyForbids(policy, "import from '"+m[1]+"'")
		}
	}
	if reNodeEval.MatchString(code) {
		return policyForbids(policy, "eval(/Function")
	}
	if strings.Contains(code, "process.binding") {
		return policyForbids(policy, "process.binding")
	}
	if policy == ScriptPolicyStrict && reNodeFetch.MatchString(code) {
		return policyForbids(policy, "fetch(")
	}
	return nil
}

func nodeDeniedModules(policy ScriptPolicy) map[string]bool {
	m := map[string]bool{
		"child_process":  true,
		"vm":             true,
		"dgram":          true,
		"cluster":        true,
		"worker_threads": true,
	}
	if policy == ScriptPolicyStrict {
		m["http"] = true
		m["https"] = true
		m["net"] = true
	}
	return m
}

func stripJSComments(src string) string {
	var b strings.Builder
	b.Grow(len(src))
	runes := []rune(src)
	i := 0
	for i < len(runes) {
		if i+1 < len(runes) && runes[i] == '/' && runes[i+1] == '/' {
			for i < len(runes) && runes[i] != '\n' {
				i++
			}
			continue
		}
		if i+1 < len(runes) && runes[i] == '/' && runes[i+1] == '*' {
			i += 2
			for i+1 < len(runes) && !(runes[i] == '*' && runes[i+1] == '/') {
				i++
			}
			if i+1 < len(runes) {
				i += 2
			}
			b.WriteByte(' ')
			continue
		}
		// skip string contents when hunting comments only — preserve as-is for require()
		if runes[i] == '"' || runes[i] == '\'' || runes[i] == '`' {
			q := runes[i]
			b.WriteRune(q)
			i++
			for i < len(runes) {
				b.WriteRune(runes[i])
				if runes[i] == '\\' && i+1 < len(runes) {
					i++
					b.WriteRune(runes[i])
					i++
					continue
				}
				if runes[i] == q {
					i++
					break
				}
				i++
			}
			continue
		}
		b.WriteRune(runes[i])
		i++
	}
	return b.String()
}
