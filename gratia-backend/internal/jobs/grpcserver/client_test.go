package grpcserver

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestClientDialsServer(t *testing.T) {
	srv := New("127.0.0.1:0", nil)
	go func() { _ = srv.Serve() }()

	deadline := time.Now().Add(2 * time.Second)
	for {
		addr := srv.Addr()
		if addr != "" && !strings.HasSuffix(addr, ":0") {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("server did not bind in time (last Addr=%q)", addr)
		}
		time.Sleep(10 * time.Millisecond)
	}

	c, err := Dial(srv.Addr())
	if err != nil {
		t.Fatalf("Dial: %v", err)
	}
	defer c.Close()

	if err := c.Ping(context.Background()); err != nil {
		t.Fatalf("Ping: %v", err)
	}

	srv.GracefulStop()
}
