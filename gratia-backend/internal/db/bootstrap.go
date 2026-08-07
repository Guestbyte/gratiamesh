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

// StartBootstrapLoop applies migrations and opens the pool, then invokes
// onReady once. setupRoutes may Connect() early for best-effort readiness;
// this loop still runs migrations even when the pool is already up (otherwise
// schema drifts and queries fail as "user not found" / missing columns).
func StartBootstrapLoop(ctx context.Context, onReady func()) {
	var once sync.Once
	go func() {
		bootstrapped := false
		for {
			select {
			case <-ctx.Done():
				return
			default:
			}

			if !bootstrapped {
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
				bootstrapped = true
				log.Printf("[boot] database ready")
				once.Do(func() {
					if onReady != nil {
						onReady()
					}
				})
				continue
			}

			if Available(ctx) {
				select {
				case <-ctx.Done():
					return
				case <-time.After(30 * time.Second):
				}
				continue
			}

			waitCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
			err := WaitForDatabase(waitCtx)
			if err == nil {
				err = Connect()
			}
			cancel()
			if err != nil {
				log.Printf("[boot] database reconnect: %v", err)
				select {
				case <-ctx.Done():
					return
				case <-time.After(3 * time.Second):
				}
				continue
			}
			log.Printf("[boot] database reconnected")
		}
	}()
}
