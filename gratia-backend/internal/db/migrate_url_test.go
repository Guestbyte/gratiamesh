package db

import "testing"

func TestMigrateDatabaseURL(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://gratia_api:pw@localhost:5432/gratiamesh")
	t.Setenv("MIGRATE_DATABASE_URL", "")
	if got := MigrateDatabaseURL(); got != "postgres://gratia_api:pw@localhost:5432/gratiamesh" {
		t.Fatalf("expected fallback to DATABASE_URL, got %q", got)
	}
	t.Setenv("MIGRATE_DATABASE_URL", "postgres://gratiamesh:admin@localhost:5432/gratiamesh")
	if got := MigrateDatabaseURL(); got != "postgres://gratiamesh:admin@localhost:5432/gratiamesh" {
		t.Fatalf("expected MIGRATE_DATABASE_URL override, got %q", got)
	}
}
