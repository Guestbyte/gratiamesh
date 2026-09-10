package platform

import (
	"encoding/json"
	"testing"

	"gratia/internal/appsettings"
)

func TestSettingsPatchHasFields(t *testing.T) {
	if settingsPatchHasFields(appsettings.Patch{}) {
		t.Fatal("empty patch should be false")
	}
	name := "Acme"
	if !settingsPatchHasFields(appsettings.Patch{AppDisplayName: &name}) {
		t.Fatal("app_display_name should count")
	}
	raw := json.RawMessage(`{"limit_tokens":1000,"period":"day"}`)
	if !settingsPatchHasFields(appsettings.Patch{DefaultUserTokenQuota: &raw}) {
		t.Fatal("quota should count")
	}
}

func TestSettingsPatchSummary(t *testing.T) {
	name := "Acme"
	s := settingsPatchSummary(appsettings.Patch{AppDisplayName: &name})
	if s != "updated app_display_name" {
		t.Fatalf("got %q", s)
	}
}

func TestPlatformToolBuildsSettingsActions(t *testing.T) {
	for _, action := range []string{"settings.get", "settings.update"} {
		have := false
		for _, a := range KnownActions() {
			if a == action {
				have = true
				break
			}
		}
		if !have {
			t.Fatalf("missing %s", action)
		}
	}
}
