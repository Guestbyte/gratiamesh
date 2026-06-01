package datasources

import "testing"

func TestProbeGit_invalidConfig(t *testing.T) {
	r := probeGit([]byte(`{}`))
	if r.OK {
		t.Fatal("expected failure")
	}
}
