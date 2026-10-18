// Command llmmock runs the OpenAI-compatible mock LLM server in dev.
//
// Usage:
//
//	go run ./cmd/llmmock -listen :8090
//	# then point the app at it:
//	#   BIFROST_BASE_URL=http://localhost:8090 make dev
//
// The mock echoes back the user message by default, or serves a fixed
// response if LLM_MOCK_FIXED is set. It is intentionally small and
// local; it is not a gateway. The GratiaMesh LLM stack connects to
// this server just like it would to Bifrost.
package main

import (
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"gratia/internal/llmmock"
)

func main() {
	listen := flag.String("listen", envOr("LLM_MOCK_LISTEN", ":8090"), "address to listen on")
	fixed := flag.String("fixed", envOr("LLM_MOCK_FIXED", ""), "fixed response (empty = echo user message)")
	flag.Parse()

	opts := []llmmock.Option{}
	if *fixed != "" {
		opts = append(opts, llmmock.WithResponse(*fixed))
	}
	s := llmmock.NewServer(opts...)
	defer s.Close()

	log.Printf("[llmmock] listening on %s (set BIFROST_BASE_URL=http://localhost%s in the app)", s.URL, *listen)

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	<-stop
	log.Printf("[llmmock] shutting down")
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

// keep http and fmt referenced (some downstream setups compile-out helpers)
var _ = http.MethodGet
var _ = fmt.Sprintf
