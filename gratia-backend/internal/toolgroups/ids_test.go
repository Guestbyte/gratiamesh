package toolgroups

import "testing"

func TestPlatformGroupForName(t *testing.T) {
	id, ok := PlatformGroupForName("gm_health")
	if !ok || id != PlatformReadID {
		t.Fatalf("gm_health => %v %v", id, ok)
	}
	id, ok = PlatformGroupForName("gm_create_tool")
	if !ok || id != PlatformWriteID {
		t.Fatalf("gm_create_tool => %v %v", id, ok)
	}
	id, ok = PlatformGroupForName("gm_publish_sandbox")
	if !ok || id != PlatformWriteID {
		t.Fatalf("gm_publish_sandbox => %v %v", id, ok)
	}
	id, ok = PlatformGroupForName("gm_list_tool_groups")
	if !ok || id != PlatformReadID {
		t.Fatalf("gm_list_tool_groups => %v %v", id, ok)
	}
	if _, ok := PlatformGroupForName("add"); ok {
		t.Fatal("non-gm should not map")
	}
	id, ok = PlatformGroupForName("gm_get_app_settings")
	if !ok || id != PlatformReadID {
		t.Fatalf("gm_get_app_settings => %v %v", id, ok)
	}
	id, ok = PlatformGroupForName("gm_update_app_settings")
	if !ok || id != PlatformWriteID {
		t.Fatalf("gm_update_app_settings => %v %v", id, ok)
	}
	id, ok = PlatformGroupForName("gm_rotate_webhook_secret")
	if !ok || id != PlatformWriteID {
		t.Fatalf("gm_rotate_webhook_secret => %v %v", id, ok)
	}
	id, ok = PlatformGroupForName("gm_emit_webhook_event")
	if !ok || id != PlatformWriteID {
		t.Fatalf("gm_emit_webhook_event => %v %v", id, ok)
	}
}
