package workspace

import "testing"

func TestClassifyToolCall(t *testing.T) {
	cases := []struct {
		name string
		mode string
		tool string
		args string
		want Decision
	}{
		{"read always allowed", ApprovalStrict, ToolReadFile, `{"path":"a.csv"}`, DecisionAllow},
		{"list always allowed", ApprovalStrict, ToolListFiles, `{"target":"data"}`, DecisionAllow},
		{"write in balanced create", ApprovalBalanced, ToolWriteFile, `{"path":"a.py","content":"x"}`, DecisionAllow},
		{"write in balanced overwrite", ApprovalBalanced, ToolWriteFile, `{"path":"a.py","content":"x","overwrite":true}`, DecisionApprove},
		{"write in strict", ApprovalStrict, ToolWriteFile, `{"path":"a.py","content":"x"}`, DecisionApprove},
		{"exec python in balanced", ApprovalBalanced, ToolExec, `{"command":"python3 analyze.py"}`, DecisionAllow},
		{"exec rm in balanced", ApprovalBalanced, ToolExec, `{"command":"rm -rf /workspace/tmp"}`, DecisionApprove},
		{"exec curl blocked", ApprovalBalanced, ToolExec, `{"command":"curl https://example.com"}`, DecisionBlock},
		{"exec pip install blocked", ApprovalBalanced, ToolExec, `{"command":"pip install requests"}`, DecisionBlock},
		{"exec git clone blocked", ApprovalBalanced, ToolExec, `{"command":"git clone https://github.com/a/b"}`, DecisionBlock},
		{"exec sudo blocked", ApprovalStrict, ToolExec, `{"command":"sudo id"}`, DecisionBlock},
		{"exec read pipe in strict", ApprovalStrict, ToolExec, `{"command":"cat /data/sales.csv | head -n 20"}`, DecisionAllow},
		{"exec python in strict", ApprovalStrict, ToolExec, `{"command":"python3 analyze.py"}`, DecisionApprove},
		{"exec redirect in strict", ApprovalStrict, ToolExec, `{"command":"cat /data/a.csv > out.csv"}`, DecisionApprove},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, _ := ClassifyToolCall(tc.mode, tc.tool, tc.args)
			if got != tc.want {
				t.Fatalf("got %s, want %s", got, tc.want)
			}
		})
	}
}
