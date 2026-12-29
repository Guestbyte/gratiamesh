package workspace

import (
	"strings"
	"testing"
)

func TestClassifyToolCall(t *testing.T) {
	cases := []struct {
		name string
		mode string
		net  string
		tool string
		args string
		want Decision
	}{
		{"read always allowed", ApprovalStrict, NetworkModeNone, ToolReadFile, `{"path":"a.csv"}`, DecisionAllow},
		{"list always allowed", ApprovalStrict, NetworkModeNone, ToolListFiles, `{"target":"data"}`, DecisionAllow},
		{"write in balanced create", ApprovalBalanced, NetworkModeNone, ToolWriteFile, `{"path":"a.py","content":"x"}`, DecisionAllow},
		{"write in balanced overwrite", ApprovalBalanced, NetworkModeNone, ToolWriteFile, `{"path":"a.py","content":"x","overwrite":true}`, DecisionApprove},
		{"write in strict", ApprovalStrict, NetworkModeNone, ToolWriteFile, `{"path":"a.py","content":"x"}`, DecisionApprove},
		{"exec python in balanced", ApprovalBalanced, NetworkModeNone, ToolExec, `{"command":"python3 analyze.py"}`, DecisionAllow},
		{"exec rm in balanced", ApprovalBalanced, NetworkModeNone, ToolExec, `{"command":"rm -rf /workspace/tmp"}`, DecisionApprove},
		{"exec curl blocked without internet", ApprovalBalanced, NetworkModeNone, ToolExec, `{"command":"curl https://example.com"}`, DecisionBlock},
		{"exec pip install blocked without internet", ApprovalBalanced, NetworkModeNone, ToolExec, `{"command":"pip install requests"}`, DecisionBlock},
		{"exec python -m pip blocked without internet", ApprovalBalanced, NetworkModeNone, ToolExec, `{"command":"python3 -m pip install pandas"}`, DecisionBlock},
		{"exec git clone blocked without internet", ApprovalBalanced, NetworkModeNone, ToolExec, `{"command":"git clone https://github.com/a/b"}`, DecisionBlock},
		{"exec curl requires approval with internet (balanced)", ApprovalBalanced, NetworkModeInternet, ToolExec, `{"command":"curl https://example.com"}`, DecisionApprove},
		{"exec pip install requires approval with internet (balanced)", ApprovalBalanced, NetworkModeInternet, ToolExec, `{"command":"pip install pandas"}`, DecisionApprove},
		{"exec python -m pip requires approval with internet (strict)", ApprovalStrict, NetworkModeInternet, ToolExec, `{"command":"python3 -m pip install requests"}`, DecisionApprove},
		{"exec git clone requires approval with internet (balanced)", ApprovalBalanced, NetworkModeInternet, ToolExec, `{"command":"git clone https://github.com/a/b"}`, DecisionApprove},
		{"exec local git status allowed in balanced without internet", ApprovalBalanced, NetworkModeNone, ToolExec, `{"command":"git status"}`, DecisionAllow},
		{"exec sudo blocked even with internet", ApprovalBalanced, NetworkModeInternet, ToolExec, `{"command":"sudo id"}`, DecisionBlock},
		{"exec docker blocked even with internet", ApprovalStrict, NetworkModeInternet, ToolExec, `{"command":"docker ps"}`, DecisionBlock},
		{"exec read pipe in strict", ApprovalStrict, NetworkModeNone, ToolExec, `{"command":"cat /data/sales.csv | head -n 20"}`, DecisionAllow},
		{"exec python in strict", ApprovalStrict, NetworkModeNone, ToolExec, `{"command":"python3 analyze.py"}`, DecisionApprove},
		{"exec redirect in strict", ApprovalStrict, NetworkModeNone, ToolExec, `{"command":"cat /data/a.csv > out.csv"}`, DecisionApprove},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, reason := ClassifyToolCallWithNetwork(tc.mode, tc.net, tc.tool, tc.args)
			if got != tc.want {
				t.Fatalf("got %s (%s), want %s", got, reason, tc.want)
			}
			if tc.net == NetworkModeNone && tc.want == DecisionBlock && strings.Contains(tc.name, "without internet") {
				if !strings.Contains(strings.ToLower(reason), "internet") {
					t.Fatalf("expected clear internet-disabled reason, got %q", reason)
				}
			}
		})
	}
}
