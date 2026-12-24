package handlers

import (
	"testing"

	"gratia/internal/resourceacl"
)

func TestValidACLTypeAndAccessLevel(t *testing.T) {
	for _, okType := range []string{resourceacl.TypeAgent, resourceacl.TypeKnowledge, resourceacl.TypeDataProduct} {
		if !validACLType(okType) {
			t.Fatalf("expected valid ACL type %q", okType)
		}
	}
	if validACLType("unknown") {
		t.Fatal("unknown ACL type must be rejected")
	}
	if lvl, ok := normalizeAccessLevel(""); !ok || lvl != resourceacl.LevelRead {
		t.Fatalf("empty level = %q %v", lvl, ok)
	}
	if lvl, ok := normalizeAccessLevel("WRITE"); !ok || lvl != resourceacl.LevelWrite {
		t.Fatalf("WRITE level = %q %v", lvl, ok)
	}
	if _, ok := normalizeAccessLevel("admin"); ok {
		t.Fatal("invalid access level must be rejected")
	}
}
