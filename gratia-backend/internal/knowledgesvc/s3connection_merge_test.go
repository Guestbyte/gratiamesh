package knowledgesvc

import (
	"encoding/json"
	"testing"
)

func TestMergeInlineS3Config_keepsSecret(t *testing.T) {
	existing, _ := json.Marshal(map[string]string{
		"aws_access_key_id":     "ak",
		"aws_secret_access_key": "sekret",
		"bucket_name":           "b",
	})
	patch, _ := json.Marshal(map[string]string{
		"aws_access_key_id": "ak2",
		"endpoint_url":      "http://minio:9000",
	})
	merged, err := MergeInlineS3Config(existing, patch)
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]string
	if err := json.Unmarshal(merged, &out); err != nil {
		t.Fatal(err)
	}
	if out["aws_secret_access_key"] != "sekret" {
		t.Fatalf("secret not kept: %q", out["aws_secret_access_key"])
	}
	if out["aws_access_key_id"] != "ak2" {
		t.Fatalf("access key not updated: %q", out["aws_access_key_id"])
	}
}
