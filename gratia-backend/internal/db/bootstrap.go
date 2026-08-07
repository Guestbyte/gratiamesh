package db

import (
	"context"
	"log"
	"sync"
	"time"
)

// TryBootstrap waits for Postgres (bounded by ctx), applies migrations and
// opens the process-wide pool. It never panics; callers decide whether to
// treat the error as fatal.
func TryBootstrap(ctx context.Context) error {
	if err := WaitForDatabase(ctx); err != nil {
		return err
	}
	if err := RunMigrations(ctx); err != nil {
		return err
	}
	if err := Connect(); err != nil {
		return err
	}
	return nil
}

// StartBootstrapLoop retries TryBootstrap until the database is usable, then
// invokes onReady once. Subsequent disconnects are left to pgxpool; this loop
// only drives first-time readiness so HTTP/gRPC can start without Postgres.
func StartBootstrapLoop(ctx context.Context, onReady func()) {
	var once sync.Once
	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			default:
			}

			if Available(ctx) {
				once.Do(func() {
					if onReady != nil {
						onReady()
					}
				})
				select {
				case <-ctx.Done():
					return
				case <-time.After(30 * time.Second):
				}
				continue
			}

			waitCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
			err := TryBootstrap(waitCtx)
			cancel()
			if err != nil {
				log.Printf("[boot] database not ready: %v", err)
				select {
				case <-ctx.Done():
					return
				case <-time.After(3 * time.Second):
				}
				continue
			}
			log.Printf("[boot] database ready")
			once.Do(func() {
				if onReady != nil {
					onReady()
				}
			})
		}
	}()
}
