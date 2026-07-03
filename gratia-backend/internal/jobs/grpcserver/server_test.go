package grpcserver

import (
	"context"
	"strings"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
)

// TestServerExposesHealth spins up the gRPC server on a random port
// and verifies the standard health service is reachable.
func TestServerExposesHealth(t *testing.T) {
	// Pick an ephemeral port via ":0" so the kernel chooses a free one.
	// The gRPC server's Addr() returns the resolved address once Serve
	// has bound the listener.
	srv := New("127.0.0.1:0", nil)
	errCh := make(chan error, 1)
	go func() { errCh <- srv.Serve() }()

	// Wait until the listener has bound and Addr() reflects a real
	// port. The pre-bind address (with :0) is considered "not ready"
	// because we don't know the kernel's choice yet.
	deadline := time.Now().Add(2 * time.Second)
	for {
		bound := srv.Addr()
		if bound != "" && !strings.HasSuffix(bound, ":0") {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("server did not bind in time (last Addr=%q)", bound)
		}
		time.Sleep(10 * time.Millisecond)
	}

	// Use a plain gRPC client to talk to the health service.
	conn, err := grpc.Dial(srv.Addr(), grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.Close()

	client := healthpb.NewHealthClient(conn)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	resp, err := client.Check(ctx, &healthpb.HealthCheckRequest{Service: ""})
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	if resp.GetStatus() != healthpb.HealthCheckResponse_SERVING {
		t.Fatalf("expected SERVING, got %v", resp.GetStatus())
	}

	srv.GracefulStop()
	// Serve may or may not return an error on graceful stop; ignore.
	select {
	case <-errCh:
	case <-time.After(time.Second):
	}
}

// fakeEnqueuer records submitted jobs in-memory; used to exercise the
// Enqueuer contract without touching Postgres.
type fakeEnqueuer struct {
	calls int
	ids   []int64
}

func (f *fakeEnqueuer) Enqueue(_ context.Context, _ string, _ []byte) (int64, error) {
	f.calls++
	id := int64(f.calls)
	f.ids = append(f.ids, id)
	return id, nil
}

// TestEnqueuerContract keeps the Enqueuer interface reachable in tests
// even before the real SubmitJob RPC lands. It does not dial a gRPC
// channel; the gRPC client wrapper will be added in R6.
func TestEnqueuerContract(t *testing.T) {
	var e Enqueuer = &fakeEnqueuer{}
	id, err := e.Enqueue(context.Background(), "IngestKnowledgeJob", []byte(`{}`))
	if err != nil {
		t.Fatalf("Enqueue: %v", err)
	}
	if id != 1 {
		t.Fatalf("expected id=1, got %d", id)
	}
}
