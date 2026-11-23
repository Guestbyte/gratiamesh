package knowledgesvc

import (
	"context"
	"path/filepath"

	"gratia/internal/db"

	"github.com/google/uuid"
)

// AzureBlobProbeSample is returned by connection probe endpoints.
type AzureBlobProbeSample struct {
	AccountURL        string   `json:"account_url"`
	Container         string   `json:"container"`
	Prefix            string   `json:"prefix"`
	ObjectCountSample int      `json:"object_count_sample"`
	Truncated         bool     `json:"truncated"`
	ObjectKeys        []string `json:"object_keys"`
}

// AzureBlobProbeResult is the probe API response.
type AzureBlobProbeResult struct {
	OK      bool                  `json:"ok"`
	Message string                `json:"message,omitempty"`
	Sample  *AzureBlobProbeSample `json:"sample,omitempty"`
}

// ProbeAzureBlobConnection tests list access and returns a sample of object keys.
func ProbeAzureBlobConnection(
	ctx context.Context,
	q *db.Queries,
	mode string,
	datasourceID uuid.UUID,
	inlineJSON []byte,
	prefix, filePattern string,
) (*AzureBlobProbeResult, error) {
	conn, err := ResolveAzureBlobConnectionFromProbeInput(ctx, q, mode, datasourceID, inlineJSON, prefix, filePattern)
	if err != nil {
		return &AzureBlobProbeResult{OK: false, Message: err.Error()}, nil
	}
	if conn.Container == "" {
		return &AzureBlobProbeResult{OK: false, Message: "container required"}, nil
	}
	objs, next, err := ListAzureBlobsPage(ctx, conn.Client, conn.Container, conn.Prefix, "", 20)
	if err != nil {
		return &AzureBlobProbeResult{OK: false, Message: err.Error()}, nil
	}
	keys := make([]string, 0, len(objs))
	pattern := conn.FilePattern
	for _, o := range objs {
		base := filepath.Base(o.Key)
		if !isSyncableKey(o.Key) || !MatchAzureBlobFilePattern(base, pattern) {
			continue
		}
		keys = append(keys, o.Key)
	}
	msg := "connected"
	if len(keys) == 0 && next == "" {
		msg = "connected (no indexable objects under prefix yet)"
	}
	accountURL := ""
	if len(inlineJSON) > 0 {
		if cfg, err := ParseAzureBlobInlineConfig(inlineJSON); err == nil {
			accountURL = cfg.AccountURL
		}
	}
	return &AzureBlobProbeResult{
		OK:      true,
		Message: msg,
		Sample: &AzureBlobProbeSample{
			AccountURL:        accountURL,
			Container:         conn.Container,
			Prefix:            conn.Prefix,
			ObjectCountSample: len(keys),
			Truncated:         next != "",
			ObjectKeys:        keys,
		},
	}, nil
}
