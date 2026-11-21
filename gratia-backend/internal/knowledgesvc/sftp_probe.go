package knowledgesvc

import (
	"context"
	"path/filepath"
	"time"
)

// SFTPProbeSample is returned by connection probe endpoints.
type SFTPProbeSample struct {
	Host              string   `json:"host"`
	RemotePath        string   `json:"remote_path"`
	BlobMode          string   `json:"blob_mode"`
	ObjectCountSample int      `json:"object_count_sample"`
	Truncated         bool     `json:"truncated"`
	ObjectKeys        []string `json:"object_keys"`
	LatencyMS         int64    `json:"latency_ms"`
}

// SFTPProbeResult is the probe API response.
type SFTPProbeResult struct {
	OK      bool             `json:"ok"`
	Message string           `json:"message,omitempty"`
	Sample  *SFTPProbeSample `json:"sample,omitempty"`
}

// ProbeSFTPConnection tests list access and returns a sample of object keys.
func ProbeSFTPConnection(ctx context.Context, inlineJSON []byte) (*SFTPProbeResult, error) {
	_ = ctx
	start := time.Now()
	conn, err := ResolveSFTPConnectionFromProbeInput(inlineJSON)
	if err != nil {
		return &SFTPProbeResult{OK: false, Message: err.Error()}, nil
	}
	defer conn.Close()

	objs, next, err := ListSFTPPage(conn.Client, conn.Config.RemotePath, 0, 20)
	if err != nil {
		return &SFTPProbeResult{OK: false, Message: err.Error()}, nil
	}
	keys := make([]string, 0, len(objs))
	pattern := conn.Config.FilePattern
	for _, o := range objs {
		base := filepath.Base(o.Path)
		if !isSyncableKey(o.Path) || !MatchSFTPFilePattern(base, pattern) {
			continue
		}
		keys = append(keys, o.Rel)
	}
	msg := "connected"
	if len(keys) == 0 && next == 0 {
		msg = "connected (no indexable objects under remote_path yet)"
	}
	return &SFTPProbeResult{
		OK:      true,
		Message: msg,
		Sample: &SFTPProbeSample{
			Host:              conn.Config.Host,
			RemotePath:        conn.Config.RemotePath,
			BlobMode:          conn.Config.BlobMode,
			ObjectCountSample: len(keys),
			Truncated:         next > 0,
			ObjectKeys:        keys,
			LatencyMS:         time.Since(start).Milliseconds(),
		},
	}, nil
}
