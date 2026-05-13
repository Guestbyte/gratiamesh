package llmgateway

import (
	"context"
	"io"
	"time"
)

type Gateway interface {
	ListModels(ctx context.Context) ([]Model, error)
	EnsureProvider(ctx context.Context, p ProviderSpec) error
	DeleteProvider(ctx context.Context, name string) error
	ChatCompletions(ctx context.Context, req ChatRequest) (io.ReadCloser, error)
	Usage(ctx context.Context, since time.Time) (UsageReport, error)
}
