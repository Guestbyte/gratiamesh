package llmgateway

import (
	"context"
	"sync"
	"testing"
	"time"
)

func TestAcquireReleaseUpstream(t *testing.T) {
	ctx := context.Background()
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		if err := AcquireUpstream(ctx); err != nil {
			t.Errorf("acquire: %v", err)
			return
		}
		time.Sleep(20 * time.Millisecond)
		ReleaseUpstream()
	}()
	go func() {
		defer wg.Done()
		if err := AcquireUpstream(ctx); err != nil {
			t.Errorf("acquire2: %v", err)
			return
		}
		ReleaseUpstream()
	}()
	wg.Wait()
}
