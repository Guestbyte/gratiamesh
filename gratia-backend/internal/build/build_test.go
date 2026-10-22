package build

import "testing"

func TestReleaseVersionEnvOverridesLdflags(t *testing.T) {
	t.Setenv("GRATIA_VERSION", "9.9.9")
	t.Setenv("APP_VERSION", "1.2.3")
	if got := ReleaseVersion(); got != "9.9.9" {
		t.Fatalf("ReleaseVersion() = %q, want 9.9.9", got)
	}
}

func TestReleaseVersionFallsBackToLdflags(t *testing.T) {
	t.Setenv("GRATIA_VERSION", "")
	t.Setenv("APP_VERSION", "")
	prev := Version
	Version = "0.2.1"
	t.Cleanup(func() { Version = prev })
	if got := ReleaseVersion(); got != "0.2.1" {
		t.Fatalf("ReleaseVersion() = %q, want 0.2.1", got)
	}
}

func TestReleaseVersionDevWhenUnknown(t *testing.T) {
	t.Setenv("GRATIA_VERSION", "")
	t.Setenv("APP_VERSION", "")
	prev := Version
	Version = "unknown"
	t.Cleanup(func() { Version = prev })
	if got := ReleaseVersion(); got != "dev" {
		t.Fatalf("ReleaseVersion() = %q, want dev", got)
	}
}

func TestReleaseCommitPrefersEnv(t *testing.T) {
	t.Setenv("GIT_SHA", "abc1234")
	t.Setenv("GIT_COMMIT", "ignored")
	if got := ReleaseCommit(); got != "abc1234" {
		t.Fatalf("ReleaseCommit() = %q, want abc1234", got)
	}
}

func TestReleaseCommitIgnoresUnknown(t *testing.T) {
	t.Setenv("GIT_SHA", "")
	t.Setenv("GIT_COMMIT", "")
	prev := Commit
	Commit = "unknown"
	t.Cleanup(func() { Commit = prev })
	if got := ReleaseCommit(); got != "" {
		t.Fatalf("ReleaseCommit() = %q, want empty", got)
	}
}
