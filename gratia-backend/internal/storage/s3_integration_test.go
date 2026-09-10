//go:build integration

package storage

import (
	"context"
	"os"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestS3SeaweedFSRoundTrip(t *testing.T) {
	endpoint := os.Getenv("S3_ENDPOINT")
	if endpoint == "" {
		t.Skip("S3_ENDPOINT not set")
	}
	t.Setenv("S3_ACCESS_KEY", envOr("S3_ACCESS_KEY", "gratia"))
	t.Setenv("S3_SECRET_KEY", envOr("S3_SECRET_KEY", "gratia_dev_secret"))
	t.Setenv("S3_BUCKET", envOr("S3_BUCKET", "gratia"))

	ctx := context.Background()
	require.NoError(t, InitFromEnv(ctx))

	key := Key(PrefixBranding, "integration-test", "probe.txt")
	body := []byte("gratia-seaweedfs-ok")
	require.NoError(t, Default().Put(ctx, key, "text/plain", body))
	got, ct, err := Default().Get(ctx, key)
	require.NoError(t, err)
	require.Equal(t, "text/plain", ct)
	require.Equal(t, body, got)
	require.NoError(t, Default().Delete(ctx, key))
}

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}
