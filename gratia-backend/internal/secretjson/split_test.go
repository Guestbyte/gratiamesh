package secretjson

import (
	"encoding/json"
	"testing"
)

func TestSplitOpenNestedPrivateKey(t *testing.T) {
	t.Setenv("GRATIA_DATA_KEY", "split-key")
	t.Setenv("JWT_SECRET", "")
	t.Setenv("WEBHOOK_SECRET_KEY", "")

	raw := []byte(`{"host":"db.internal","password":"s3cret","service_account_json":{"client_email":"a@b.c","private_key":"-----BEGIN PRIVATE KEY-----\nabc\n-----END PRIVATE KEY-----\n"}}`)
	pub, enc, err := Split(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(enc) == 0 {
		t.Fatal("expected seal")
	}
	var public map[string]any
	if err := json.Unmarshal(pub, &public); err != nil {
		t.Fatal(err)
	}
	if _, ok := public["password"]; ok {
		t.Fatalf("password leaked into public json: %s", pub)
	}
	sa := public["service_account_json"].(map[string]any)
	if _, ok := sa["private_key"]; ok {
		t.Fatal("private_key leaked")
	}
	if sa["client_email"] != "a@b.c" {
		t.Fatalf("client_email = %v", sa["client_email"])
	}
	if public["host"] != "db.internal" {
		t.Fatalf("host = %v", public["host"])
	}

	opened, err := Open(pub, enc)
	if err != nil {
		t.Fatal(err)
	}
	var full map[string]any
	if err := json.Unmarshal(opened, &full); err != nil {
		t.Fatal(err)
	}
	if full["password"] != "s3cret" {
		t.Fatalf("password = %v", full["password"])
	}
	openedSA := full["service_account_json"].(map[string]any)
	if openedSA["private_key"] == "" {
		t.Fatal("private_key missing after open")
	}
}

func TestSplitWithoutSecrets(t *testing.T) {
	t.Setenv("GRATIA_DATA_KEY", "")
	t.Setenv("JWT_SECRET", "")
	raw := []byte(`{"host":"db","port":5432}`)
	pub, enc, err := Split(raw)
	if err != nil {
		t.Fatal(err)
	}
	if enc != nil {
		t.Fatalf("enc = %v", enc)
	}
	opened, err := Open(pub, nil)
	if err != nil {
		t.Fatal(err)
	}
	if string(opened) == "" {
		t.Fatal("empty public")
	}
}

func TestOpenLegacyPlaintext(t *testing.T) {
	raw := []byte(`{"password":"still-here","host":"h"}`)
	got, err := Open(raw, nil)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(raw) {
		t.Fatalf("got %s", got)
	}
}
