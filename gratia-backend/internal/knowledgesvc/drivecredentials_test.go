package knowledgesvc

import (
	"encoding/json"
	"testing"
)

func TestValidateServiceAccountJSON_missingField(t *testing.T) {
	sa := map[string]string{"type": "service_account"}
	err := ValidateServiceAccountJSON(sa)
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestMarshalDriveInlineConfig_roundTrip(t *testing.T) {
	sa := map[string]string{
		"auth_provider_x509_cert_url": "https://www.googleapis.com/oauth2/v1/certs",
		"auth_uri":                    "https://accounts.google.com/o/oauth2/auth",
		"client_email":                "svc@proj.iam.gserviceaccount.com",
		"client_id":                   "123",
		"client_x509_cert_url":        "https://www.googleapis.com/robot/v1/metadata/x509/svc",
		"private_key":                 "-----BEGIN PRIVATE KEY-----\nabc\n-----END PRIVATE KEY-----\n",
		"private_key_id":              "keyid",
		"project_id":                  "proj",
		"token_uri":                   "https://oauth2.googleapis.com/token",
		"type":                        "service_account",
		"universe_domain":             "googleapis.com",
	}
	raw, err := MarshalDriveInlineConfig(sa)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := ParseServiceAccountJSON(raw)
	if err != nil {
		t.Fatal(err)
	}
	if parsed["client_email"] != sa["client_email"] {
		t.Fatalf("client_email mismatch")
	}
}

func TestMergeDriveInlineConfig_keepsPrivateKey(t *testing.T) {
	base, _ := MarshalDriveInlineConfig(map[string]string{
		"auth_provider_x509_cert_url": "https://www.googleapis.com/oauth2/v1/certs",
		"auth_uri":                    "https://accounts.google.com/o/oauth2/auth",
		"client_email":                "a@b.com",
		"client_id":                   "1",
		"client_x509_cert_url":        "https://x",
		"private_key":                 "secret",
		"private_key_id":              "kid",
		"project_id":                  "p",
		"token_uri":                   "https://oauth2.googleapis.com/token",
		"type":                        "service_account",
		"universe_domain":             "googleapis.com",
	})
	patch, _ := json.Marshal(DriveInlineConfig{
		ServiceAccountJSON: map[string]string{"client_email": "new@b.com"},
	})
	out, err := MergeDriveInlineConfig(base, patch)
	if err != nil {
		t.Fatal(err)
	}
	sa, err := ParseServiceAccountJSON(out)
	if err != nil {
		t.Fatal(err)
	}
	if sa["private_key"] != "secret" {
		t.Fatalf("private_key should be preserved, got %q", sa["private_key"])
	}
	if sa["client_email"] != "new@b.com" {
		t.Fatalf("client_email should update")
	}
}
