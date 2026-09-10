package datasources

import (
	"encoding/json"
	"testing"
)

func TestRedactConfigJSON_SQLPassword(t *testing.T) {
	in := []byte(`{"host":"db.example","user":"u","password":"s3cret","port":5432}`)
	out := RedactConfigJSON(in)
	var m map[string]any
	if err := json.Unmarshal(out, &m); err != nil {
		t.Fatal(err)
	}
	if _, ok := m["password"]; ok {
		t.Fatalf("password still present: %s", out)
	}
	if m["host"] != "db.example" || m["user"] != "u" {
		t.Fatalf("non-secret fields lost: %s", out)
	}
}

func TestRedactConfigJSON_S3AndGitAndDrive(t *testing.T) {
	in := []byte(`{
		"aws_access_key_id":"AKIA",
		"aws_secret_access_key":"sekrit",
		"user_pat":"ghp_x",
		"service_account_json":{"client_email":"a@b.c","private_key":"PEM"}
	}`)
	out := RedactConfigJSON(in)
	var m map[string]any
	if err := json.Unmarshal(out, &m); err != nil {
		t.Fatal(err)
	}
	if _, ok := m["aws_secret_access_key"]; ok {
		t.Fatal("aws secret leaked")
	}
	if _, ok := m["user_pat"]; ok {
		t.Fatal("user_pat leaked")
	}
	if m["aws_access_key_id"] != "AKIA" {
		t.Fatal("access key id should remain")
	}
	sa, ok := m["service_account_json"].(map[string]any)
	if !ok {
		t.Fatal("expected nested sa")
	}
	if _, ok := sa["private_key"]; ok {
		t.Fatal("private_key leaked")
	}
	if sa["client_email"] != "a@b.c" {
		t.Fatal("client_email should remain")
	}
}

func TestMergeSecrets_KeepsBlankPassword(t *testing.T) {
	existing := []byte(`{"host":"h","password":"keep-me"}`)
	incoming := []byte(`{"host":"h2","password":""}`)
	merged, err := MergeSecrets(incoming, existing)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(merged, &m); err != nil {
		t.Fatal(err)
	}
	if m["password"] != "keep-me" {
		t.Fatalf("want keep-me, got %v", m["password"])
	}
	if m["host"] != "h2" {
		t.Fatalf("host should update: %v", m["host"])
	}
}

func TestMergeSecrets_NestedPrivateKey(t *testing.T) {
	existing := []byte(`{"service_account_json":{"client_email":"old@x","private_key":"OLDPEM"}}`)
	incoming := []byte(`{"service_account_json":{"client_email":"new@x","private_key":""}}`)
	merged, err := MergeSecrets(incoming, existing)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(merged, &m); err != nil {
		t.Fatal(err)
	}
	sa := m["service_account_json"].(map[string]any)
	if sa["private_key"] != "OLDPEM" {
		t.Fatalf("private_key: %v", sa["private_key"])
	}
	if sa["client_email"] != "new@x" {
		t.Fatalf("client_email: %v", sa["client_email"])
	}
}

func TestMergeSecrets_ExplicitOverwrite(t *testing.T) {
	existing := []byte(`{"password":"old"}`)
	incoming := []byte(`{"password":"new"}`)
	merged, err := MergeSecrets(incoming, existing)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(merged, &m); err != nil {
		t.Fatal(err)
	}
	if m["password"] != "new" {
		t.Fatalf("got %v", m["password"])
	}
}
