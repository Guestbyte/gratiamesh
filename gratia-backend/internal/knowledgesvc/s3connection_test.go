package knowledgesvc

import (
	"encoding/json"
	"testing"
)

func TestValidateS3CreateInput_externalInlineWholeBucket(t *testing.T) {
	inline, err := json.Marshal(map[string]string{
		"aws_access_key_id":     "minioadmin",
		"aws_secret_access_key": "minioadmin",
		"aws_region":            "us-east-1",
		"endpoint_url":          "http://minio:9000",
		"bucket_name":           "external-demo",
	})
	if err != nil {
		t.Fatal(err)
	}
	mode, dsID, cfg, err := ValidateS3CreateInput("external_inline", "", "", inline)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if mode.String != "external_inline" || !mode.Valid {
		t.Fatalf("mode: %+v", mode)
	}
	if dsID.Valid {
		t.Fatal("expected no datasource")
	}
	if len(cfg) == 0 {
		t.Fatal("expected inline config preserved")
	}
}

func TestValidateS3CreateInput_externalInlineWithPrefix(t *testing.T) {
	inline, _ := json.Marshal(map[string]string{
		"aws_access_key_id":     "ak",
		"aws_secret_access_key": "sk",
		"bucket_name":           "b",
		"path_prefix":           "docs/",
	})
	_, _, _, err := ValidateS3CreateInput("external_inline", "", "", inline)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}
