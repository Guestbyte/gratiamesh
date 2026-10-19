package auth

import "testing"

func TestProductionEnv(t *testing.T) {
	t.Setenv("APP_ENV", "production")
	if !ProductionEnv() {
		t.Fatal("production")
	}
	t.Setenv("APP_ENV", "prod")
	if !ProductionEnv() {
		t.Fatal("prod")
	}
	t.Setenv("APP_ENV", "development")
	if ProductionEnv() {
		t.Fatal("development must keep the seed login")
	}
	t.Setenv("APP_ENV", "")
	if ProductionEnv() {
		t.Fatal("unset APP_ENV must keep the seed login")
	}
}

func TestSeedRootPasswordVerifies(t *testing.T) {
	const seed = "$argon2id$v=19$m=65536,t=1,p=4$/S3ot5KsLsMFzjPw+rlKvg$pZ+X2fwNrLJbskUvHWh9OUT4GWWgI3KV9aKkFgTEJkI"
	ok, err := VerifyPassword("root", seed)
	if err != nil || !ok {
		t.Fatalf("migration 00001 hash must match password root: ok=%v err=%v", ok, err)
	}
	ok, err = VerifyPassword("other", seed)
	if err != nil || ok {
		t.Fatalf("other password must not match: ok=%v err=%v", ok, err)
	}
}
