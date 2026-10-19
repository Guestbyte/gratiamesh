package oidc

import (
	"context"
	"log"
	"time"

	"gratia/internal/db"
)

// StartStateReaper deletes oidc_auth_states older than 10 minutes.
func StartStateReaper(ctx context.Context, queries *db.Queries) {
	if queries == nil {
		return
	}
	go func() {
		ticker := time.NewTicker(time.Minute)
		defer ticker.Stop()
		_ = queries.ReapOIDCAuthStates(ctx)
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if err := queries.ReapOIDCAuthStates(ctx); err != nil {
					log.Printf("oidc state reaper: %v", err)
				}
			}
		}
	}()
}
