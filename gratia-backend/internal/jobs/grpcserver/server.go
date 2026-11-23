// Package grpcserver exposes a tiny gRPC interface that the api pod uses
// to enqueue background jobs onto a worker pod's runner without going
// through the public HTTP API.
//
// The interface is intentionally minimal: this package only wraps the
// standard grpc.health.v1 service so Kubernetes probes can target the
// gRPC port (workerConfig.grpcPort, default 8081) without depending on
// a custom .proto file.
//
// The actual job submission path (R6) will use the same gRPC server
// once protoc-generated stubs land in the repo; for now, the worker
// keeps the existing local jobs runner and the API can still enqueue
// jobs by writing to gratia.background_jobs directly via Postgres.
package grpcserver

import (
	"context"
	"fmt"
	"log"
	"net"
	"os"
	"sync"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/reflection"
)

// Enqueuer is the contract a future SubmitJob RPC will use. The
// concrete implementation lives in the jobs package; this server
// stays interface-only so unit tests can swap in a fake.
type Enqueuer interface {
	Enqueue(ctx context.Context, kind string, args []byte) (int64, error)
}

// Server wraps a grpc.Server hosting the standard health service plus
// (in a follow-up) the JobRouter service. Currently it only exposes
// health and reflection so workers can be probed on the gRPC port.
type Server struct {
	grpc    *grpc.Server
	mu      sync.RWMutex
	address string
	enq     Enqueuer
}

// New constructs a Server bound to the given TCP address.
func New(address string, enq Enqueuer) *Server {
	s := &Server{address: address, enq: enq}
	s.grpc = grpc.NewServer()

	healthSrv := health.NewServer()
	healthpb.RegisterHealthServer(s.grpc, healthSrv)
	healthSrv.SetServingStatus("", healthpb.HealthCheckResponse_SERVING)

	reflection.Register(s.grpc)
	return s
}

// Addr returns the bound address. Only meaningful after Serve has run
// and resolved the listener.
func (s *Server) Addr() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.address
}

// Serve binds and blocks until the gRPC server exits. The returned
// error is non-nil only when the listener fails to bind.
func (s *Server) Serve() error {
	s.mu.RLock()
	bind := s.address
	s.mu.RUnlock()
	lis, err := net.Listen("tcp", bind)
	if err != nil {
		return fmt.Errorf("grpcserver: listen %s: %w", bind, err)
	}
	s.mu.Lock()
	s.address = lis.Addr().String()
	addr := s.address
	s.mu.Unlock()
	log.Printf("[grpcserver] listening on %s", addr)
	return s.grpc.Serve(lis)
}

// GracefulStop blocks in-flight RPCs up to the configured timeout.
func (s *Server) GracefulStop() {
	const timeout = 5 * time.Second
	done := make(chan struct{})
	go func() {
		s.grpc.GracefulStop()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(timeout):
		s.grpc.Stop()
	}
}

// _ keeps the os import used (host info reserved for future Ping RPC).
var _ = os.Getenv
