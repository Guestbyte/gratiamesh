package db

import "testing"

func TestAutoMigrateEnabled(t *testing.T) {
	t.Setenv("GRATIA_AUTO_MIGRATE", "")
	if !AutoMigrateEnabled() {
		t.Fatal("expected default enabled")
	}
	t.Setenv("GRATIA_AUTO_MIGRATE", "false")
	if AutoMigrateEnabled() {
		t.Fatal("expected disabled for false")
	}
	t.Setenv("GRATIA_AUTO_MIGRATE", "0")
	if AutoMigrateEnabled() {
		t.Fatal("expected disabled for 0")
	}
}

func TestDatabaseURLDefault(t *testing.T) {
	t.Setenv("DATABASE_URL", "")
	want := "postgres://gratia:gratia@localhost:5432/gratia?sslmode=disable&search_path=gratia,public"
	if got := DatabaseURL(); got != want {
		t.Fatalf("DatabaseURL() = %q, want %q", got, want)
	}
}
