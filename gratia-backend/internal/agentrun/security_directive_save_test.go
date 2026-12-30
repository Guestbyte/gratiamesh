package agentrun

import (
	"strings"
	"testing"
)

func TestSecurityDirectiveForbidsUnconfirmedSaves(t *testing.T) {
	if !strings.Contains(withSecurityDirective("base"), "Never claim that a file, record, or data was saved") {
		t.Fatal("security directive must forbid claiming unconfirmed saves")
	}
}
