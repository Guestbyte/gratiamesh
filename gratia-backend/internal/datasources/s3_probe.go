package datasources

import (
	"context"
	"encoding/json"
	"strings"

	"gratia/internal/storage"
)

func probeS3(configJSON []byte) ProbeResult {
	var cfg storage.InlineS3Config
	if err := json.Unmarshal(configJSON, &cfg); err != nil {
		return ProbeResult{OK: false, Message: "invalid config: " + err.Error()}
	}
	if strings.TrimSpace(cfg.BucketName) == "" {
		return ProbeResult{OK: false, Message: "bucket_name required"}
	}
	if strings.TrimSpace(cfg.AWSAccessKeyID) == "" || strings.TrimSpace(cfg.AWSSecretAccessKey) == "" {
		return ProbeResult{OK: false, Message: "aws credentials required"}
	}
	st, err := storage.StoreFromInlineConfig(cfg)
	if err != nil {
		return ProbeResult{OK: false, Message: err.Error()}
	}
	prefix := strings.TrimPrefix(strings.TrimSpace(cfg.PathPrefix), "/")
	_, truncated, err := storage.ListPrefixSample(context.Background(), st, cfg.BucketName, prefix, 8)
	if err != nil {
		return ProbeResult{OK: false, Message: err.Error()}
	}
	msg := "connected"
	if truncated {
		msg = "connected (prefix has more objects)"
	}
	return ProbeResult{OK: true, Message: msg}
}
