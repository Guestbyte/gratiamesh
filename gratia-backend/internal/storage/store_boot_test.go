package storage

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestStatus_DisabledWhenNoEndpoint(t *testing.T) {
	t.Setenv("S3_ENDPOINT", "")
	t.Setenv("S3_ENABLED", "")
	assert.Equal(t, "disabled", Status())
}

func TestProbe_DisabledWhenNoEndpoint(t *testing.T) {
	t.Setenv("S3_ENDPOINT", "")
	st, detail, lat := Probe(context.Background())
	assert.Equal(t, "disabled", st)
	assert.Empty(t, detail)
	assert.Equal(t, int64(0), lat)
}

func TestProbe_UnavailableWhenEndpointDown(t *testing.T) {
	t.Setenv("S3_ENDPOINT", "http://127.0.0.1:1")
	t.Setenv("S3_ACCESS_KEY", "k")
	t.Setenv("S3_SECRET_KEY", "s")
	t.Setenv("S3_BUCKET", "gratia")
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	st, detail, _ := Probe(ctx)
	assert.Equal(t, "unavailable", st)
	assert.NotEmpty(t, detail)
}

func TestInitFromEnv_MissingKeys(t *testing.T) {
	t.Setenv("S3_ENDPOINT", "http://127.0.0.1:8333")
	t.Setenv("S3_ACCESS_KEY", "")
	t.Setenv("S3_SECRET_KEY", "")
	err := InitFromEnv(context.Background())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "S3_ACCESS_KEY")
}

func TestStartReconnectLoop_PromotesStore(t *testing.T) {
	t.Setenv("S3_ENDPOINT", "")
	SetDefault(&noopStore{})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	StartReconnectLoop(ctx, 50*time.Millisecond)
	time.Sleep(120 * time.Millisecond)
	assert.Equal(t, "disabled", Status())
}
