package operator

import "testing"

func TestValidateScriptPolicyLevels(t *testing.T) {
	fib := "def execute(input: dict) -> dict:\n    return {\"ok\": True}\n"
	if err := ValidateScriptPolicy(fib, "python", ScriptPolicyStandard); err != nil {
		t.Fatalf("fib standard: %v", err)
	}
	fetch := "def execute(input):\n    import urllib.request\n    urllib.request.urlopen('https://x')\n"
	if err := ValidateScriptPolicy(fetch, "python", ScriptPolicyStandard); err != nil {
		t.Fatalf("urllib standard: %v", err)
	}
	if err := ValidateScriptPolicy(fetch, "python", ScriptPolicyStrict); err == nil {
		t.Fatal("expected urllib blocked on strict")
	}
	shell := "def execute(input):\n    import subprocess\n    subprocess.run(['ls'])\n"
	if err := ValidateScriptPolicy(shell, "python", ScriptPolicyOpen); err != nil {
		t.Fatalf("open should allow: %v", err)
	}
	if err := ValidateScriptPolicy(shell, "python", ScriptPolicyStandard); err == nil {
		t.Fatal("expected subprocess blocked")
	}
	emptyMsg := "def execute(input):\n    return {\"ok\": False, \"error\": \"numbers must be a non-empty list of numbers\"}\n"
	if err := ValidateScriptPolicy(emptyMsg, "python", ScriptPolicyStandard); err != nil {
		t.Fatalf("false positive pty in empty: %v", err)
	}
	// Denied token only inside a string must not trip the policy.
	strOnly := "def execute(input):\n    return {\"note\": \"do not import subprocess here\"}\n"
	if err := ValidateScriptPolicy(strOnly, "python", ScriptPolicyStandard); err != nil {
		t.Fatalf("subprocess inside string: %v", err)
	}
	evalCall := "def execute(input):\n    return eval(input.get('x'))\n"
	if err := ValidateScriptPolicy(evalCall, "python", ScriptPolicyStandard); err == nil {
		t.Fatal("expected eval blocked")
	}
}

func TestValidateScriptPolicyNodeAndGo(t *testing.T) {
	nodeOK := "async function execute(input) { const res = await fetch(url); return res; }"
	if err := ValidateScriptPolicy(nodeOK, "nodejs", ScriptPolicyStandard); err != nil {
		t.Fatalf("node fetch standard: %v", err)
	}
	if err := ValidateScriptPolicy(nodeOK, "nodejs", ScriptPolicyStrict); err == nil {
		t.Fatal("expected fetch blocked on strict")
	}
	nodeBad := "function execute(input) { require('child_process').exec('id'); }"
	if err := ValidateScriptPolicy(nodeBad, "nodejs", ScriptPolicyStandard); err == nil {
		t.Fatal("expected child_process blocked")
	}
	goHTTP := "import (\n\t\"net/http\"\n)\nfunc Execute(input map[string]interface{}) (interface{}, error) { return nil, nil }"
	if err := ValidateScriptPolicy(goHTTP, "go", ScriptPolicyStandard); err != nil {
		t.Fatalf("go net/http standard: %v", err)
	}
	if err := ValidateScriptPolicy(goHTTP, "go", ScriptPolicyStrict); err == nil {
		t.Fatal("expected net/http blocked on strict")
	}
}

func TestParseDeployConfigGuardrails(t *testing.T) {
	cfg := ParseDeployConfig([]byte(`{"egress":"internal","script_policy":"strict"}`), "x", "", "python")
	if cfg.Egress != EgressInternal || cfg.AllowEgressHTTPS || cfg.ScriptPolicy != ScriptPolicyStrict {
		t.Fatalf("got %+v", cfg)
	}
	cfg = ParseDeployConfig([]byte(`{"egress_https":false}`), "x", "", "python")
	if cfg.Egress != EgressInternal || cfg.AllowEgressHTTPS {
		t.Fatalf("egress_https false: %+v", cfg)
	}
	cfg = ParseDeployConfig(nil, "x", "", "python")
	if cfg.Egress != EgressWeb || !cfg.AllowEgressHTTPS || cfg.ScriptPolicy != ScriptPolicyOpen {
		t.Fatalf("defaults: %+v", cfg)
	}
}
