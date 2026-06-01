package llmgateway

import (
	"context"

	"gratia/internal/db"
)

func NewGateway(baseURL string) (Gateway, error) {
	cache, err := newRistrettoCache()
	if err != nil {
		return NewBifrostClient(baseURL), nil
	}
	c := NewBifrostClient(baseURL).(*BifrostClient)
	return c.withCache(cache), nil
}

func TriggerReconcile(ctx context.Context, g Gateway, q *db.Queries) error {
	client, ok := g.(*BifrostClient)
	if !ok {
		return nil
	}
	_, err := client.ReconcileAll(ctx, q)
	return err
}
