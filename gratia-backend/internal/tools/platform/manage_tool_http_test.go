package platform

import (
	"testing"

	"gratia/internal/db"
	"gratia/internal/toolgroups"

	"github.com/google/uuid"
)

func TestToolHTTPActionsRegistered(t *testing.T) {
	for _, a := range []string{"tools.http.list", "tools.http.get", "tools.http.update"} {
		if !HasAction(a) {
			t.Fatalf("missing action %s", a)
		}
	}
}

func TestToolHTTPSummary(t *testing.T) {
	tool := db.GratiaTool{ID: uuid.New(), Name: "demo", ToolType: "mcp"}
	m := toolHTTPSummary(nil, tool)
	if m["enabled"] != false || m["tool_name"] != "demo" {
		t.Fatalf("%v", m)
	}
	epID := uuid.MustParse("55555555-5555-5555-5555-555555555555")
	ep := &db.GratiaToolHTTPEndpoint{ID: epID, Enabled: true, TimeoutMs: 30000, RateLimitPerMinute: 60, MaxBodyBytes: 65536}
	m = toolHTTPSummary(ep, tool)
	if m["endpoint_path"] != "/api/v1/t/"+epID.String() {
		t.Fatalf("%v", m)
	}
}

func TestPlatformGroupForToolHTTPNames(t *testing.T) {
	id, ok := toolgroups.PlatformGroupForName("gm_list_tool_http_endpoints")
	if !ok || id != toolgroups.PlatformReadID {
		t.Fatalf("list => %v %v", id, ok)
	}
	id, ok = toolgroups.PlatformGroupForName("gm_get_tool_http")
	if !ok || id != toolgroups.PlatformReadID {
		t.Fatalf("get => %v %v", id, ok)
	}
	id, ok = toolgroups.PlatformGroupForName("gm_update_tool_http")
	if !ok || id != toolgroups.PlatformWriteID {
		t.Fatalf("update => %v %v", id, ok)
	}
}
