package grpcserver

import (
	"context"
	"fmt"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
)

// Client is a small dial-once gRPC client used by the api pod to
// verify the worker is alive on the gRPC port. SubmitJob will live
// here once the generated stubs land (R6 follow-up).
type Client struct {
	conn   *grpc.ClientConn
	health healthpb.HealthClient
}

// Dial opens a blocking gRPC connection to addr. Use Close to release
// the connection. The transport is insecure because the worker gRPC
// port is reachable only from inside the cluster (NetworkPolicy
// enforced at the chart level — see R8).
func Dial(addr string) (*Client, error) {
	conn, err := grpc.NewClient(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return nil, fmt.Errorf("grpcserver.Dial %s: %w", addr, err)
	}
	return &Client{conn: conn, health: healthpb.NewHealthClient(conn)}, nil
}

// Close releases the underlying connection.
func (c *Client) Close() error { return c.conn.Close() }

// Ping runs the standard health check. Returns nil if the worker is
// SERVING on the empty service name.
func (c *Client) Ping(ctx context.Context) error {
	resp, err := c.health.Check(ctx, &healthpb.HealthCheckRequest{Service: ""})
	if err != nil {
		return err
	}
	if resp.GetStatus() != healthpb.HealthCheckResponse_SERVING {
		return fmt.Errorf("worker not serving: %v", resp.GetStatus())
	}
	return nil
}
