package handlers

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/iotest"
	"time"

	"gratia/internal/auth"
	"gratia/internal/db"
	"gratia/internal/llmgateway"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type poolStreamParts struct {
	parts []string
}

// The last read returns data together with EOF, as an HTTP response body can.
func (r *poolStreamParts) Read(p []byte) (int, error) {
	if len(r.parts) == 0 {
		return 0, io.EOF
	}
	n := copy(p, r.parts[0])
	r.parts[0] = r.parts[0][n:]
	if r.parts[0] == "" {
		r.parts = r.parts[1:]
	}
	if len(r.parts) == 0 {
		return n, io.EOF
	}
	return n, nil
}

func TestPoolStreamRewritesEveryChunk(t *testing.T) {
	for _, nl := range []string{"\n", "\r\n"} {
		first := strings.Join([]string{
			": keepalive", "",
			"data: {\"id\":\"1\",\"model\":\"gpt-5-mini-2025-08-07\",\"choices\":[{\"delta\":{\"role\":\"assistant\"}}]}", "", "",
		}, nl)
		rest := strings.Join([]string{
			"event: message",
			"data: {\"id\":\"2\",\"model\":\"gpt-5-mini-2025-08-07\",\"choices\":[{\"delta\":{\"content\":\"hello\"}}]}", "",
			"data:{\"id\":\"3\",\"model\":\"gpt-5-mini-2025-08-07\",\"choices\":[]}", "",
			"data: [DONE]", "",
			"data: {\"id\":\"4\",\"model\":\"gpt-5-mini-2025-08-07\",\"choices\":[],\"usage\":{\"prompt_tokens\":3,\"completion_tokens\":2}}",
		}, nl)
		readers := map[string]io.Reader{
			"eof with data": &poolStreamParts{parts: []string{first, rest}},
			"one byte":      iotest.OneByteReader(strings.NewReader(first + rest)),
		}
		for name, in := range readers {
			t.Run(fmt.Sprintf("%s/%q", name, nl), func(t *testing.T) {
				r, err := newUpstreamModelRewriter(in, "pool-prod")
				if err != nil {
					t.Fatal(err)
				}
				var out strings.Builder
				buf := make([]byte, 17)
				for {
					n, err := r.Read(buf)
					out.Write(buf[:n])
					if err == io.EOF {
						break
					}
					if err != nil {
						t.Fatal(err)
					}
				}
				got := out.String()
				inLines := strings.Split(first+rest, nl)
				outLines := strings.Split(got, nl)
				if len(inLines) != len(outLines) {
					t.Fatalf("SSE framing changed: %q", got)
				}
				count := 0
				for i, line := range outLines {
					payload, ok := strings.CutPrefix(line, "data:")
					payload = strings.TrimSpace(payload)
					if !ok || payload == "[DONE]" {
						if line != inLines[i] {
							t.Fatalf("non-JSON line changed: got %q, want %q", line, inLines[i])
						}
						continue
					}
					var chunk map[string]any
					if err := json.Unmarshal([]byte(payload), &chunk); err != nil {
						t.Fatalf("invalid JSON chunk %q: %v", line, err)
					}
					if chunk["model"] != "pool-prod" {
						t.Errorf("chunk %v model = %v, want pool-prod", chunk["id"], chunk["model"])
					}
					count++
				}
				if count != 4 {
					t.Fatalf("got %d JSON chunks, want 4: %q", count, got)
				}
			})
		}
	}
}

type usageCapture struct {
	mu      sync.Mutex
	inserts [][]any
}

func (c *usageCapture) TraceQueryStart(ctx context.Context, _ *pgx.Conn, data pgx.TraceQueryStartData) context.Context {
	if strings.Contains(data.SQL, "INSERT INTO gratia.usage_log") {
		c.mu.Lock()
		c.inserts = append(c.inserts, append([]any(nil), data.Args...))
		c.mu.Unlock()
	}
	return ctx
}

func (c *usageCapture) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

// captureUsageDB is a minimal Postgres wire server: the tracer records query
// arguments, and every query receives an error response.
func captureUsageDB(t *testing.T) *usageCapture {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	send := func(c net.Conn, typ byte, payload []byte) {
		msg := []byte{typ, 0, 0, 0, 0}
		binary.BigEndian.PutUint32(msg[1:], uint32(len(payload)+4))
		_, _ = c.Write(append(msg, payload...))
	}
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				defer c.Close()
				var size [4]byte
				if _, err := io.ReadFull(c, size[:]); err != nil {
					return
				}
				if _, err := io.CopyN(io.Discard, c, int64(binary.BigEndian.Uint32(size[:]))-4); err != nil {
					return
				}
				send(c, 'R', []byte{0, 0, 0, 0})
				send(c, 'Z', []byte{'I'})
				failed := false
				for {
					var typ [1]byte
					if _, err := io.ReadFull(c, typ[:]); err != nil {
						return
					}
					if _, err := io.ReadFull(c, size[:]); err != nil {
						return
					}
					if _, err := io.CopyN(io.Discard, c, int64(binary.BigEndian.Uint32(size[:]))-4); err != nil {
						return
					}
					queryErr := []byte("SERROR\x00C23514\x00Mmock database\x00\x00")
					switch typ[0] {
					case 'Q':
						send(c, 'E', queryErr)
						send(c, 'Z', []byte{'I'})
					case 'P', 'B', 'D', 'E':
						if !failed {
							send(c, 'E', queryErr)
							failed = true
						}
					case 'S':
						failed = false
						send(c, 'Z', []byte{'I'})
					case 'X':
						return
					}
				}
			}()
		}
	}()
	capture := &usageCapture{}
	cfg, err := pgxpool.ParseConfig(fmt.Sprintf("postgres://test@%s/test?sslmode=disable", ln.Addr()))
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConnConfig.Tracer = capture
	pool, err := pgxpool.NewWithConfig(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	prev := db.Pool
	db.Pool = pool
	t.Cleanup(func() {
		db.Pool = prev
		pool.Close()
		ln.Close()
	})
	return capture
}

func TestPoolStreamUsageLogging(t *testing.T) {
	capture := captureUsageDB(t)
	userID, poolID, realID := uuid.New(), uuid.New(), uuid.New()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	ctx, _ = llmgateway.WithUsageAccumulator(auth.ContextWithUserID(ctx, userID))
	llmgateway.RecordPoolResolution(ctx, llmgateway.PoolRouteTrace{
		RequestedModel:  "pool-prod",
		RouteID:         poolID,
		ResolvedLLMID:   realID,
		ResolvedModel:   "gpt-5-mini",
		ReasoningEffort: "high",
		Strategy:        "priority",
		RouteReason:     "priority",
		Attempts:        []llmgateway.PoolAttemptTrace{{LLMID: realID.String(), Status: "ok"}},
	})
	body := "data: {\"model\":\"gpt-5-mini-2025-08-07\",\"choices\":[]}\n\n" +
		"data: {\"model\":\"gpt-5-mini-2025-08-07\",\"choices\":[],\"usage\":{\"prompt_tokens\":3,\"completion_tokens\":2}}\n\n" +
		"data: [DONE]\n\n"
	resp := &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}
	rec := httptest.NewRecorder()
	servePoolChatStream(rec, ctx, time.Now(), resp, db.GratiaLLM{ID: realID, Name: "real-model"}, "pool-prod", "gpt-5-mini", chatRequestMeta{})

	capture.mu.Lock()
	defer capture.mu.Unlock()
	if len(capture.inserts) != 1 {
		t.Fatalf("got %d usage inserts, want 1", len(capture.inserts))
	}
	args := capture.inserts[0]
	migration, err := os.ReadFile("../../migrations/00138_finops_and_runs_read_all.sql")
	if err != nil {
		t.Fatal(err)
	}
	match := regexp.MustCompile("CHECK \\(source IN \\(([^)]*)\\)\\)").FindSubmatch(migration)
	if match == nil {
		t.Fatal("usage_log source constraint not found")
	}
	var allowed []string
	for _, v := range strings.Split(string(match[1]), ",") {
		allowed = append(allowed, strings.Trim(strings.TrimSpace(v), "'"))
	}
	source, _ := args[10].(string)
	if source != "raw" || !slices.Contains(allowed, source) {
		t.Errorf("source = %q, want raw (allowed: %v)", source, allowed)
	}
	if got, ok := args[1].(uuid.NullUUID); !ok || !got.Valid || got.UUID != realID {
		t.Errorf("llm_id = %v, want real model %v", args[1], realID)
	}
	if args[5] != int32(3) || args[6] != int32(2) {
		t.Errorf("tokens = %v/%v, want 3/2", args[5], args[6])
	}
	var meta map[string]any
	raw, _ := args[8].([]byte)
	if err := json.Unmarshal(raw, &meta); err != nil {
		t.Fatal(err)
	}
	want := map[string]any{
		"stream":           true,
		"requested_model":  "pool-prod",
		"route_id":         poolID.String(),
		"resolved_model":   "gpt-5-mini",
		"resolved_llm_id":  realID.String(),
		"reasoning_effort": "high",
		"route_reason":     "priority",
		"route_strategy":   "priority",
	}
	for k, v := range want {
		if meta[k] != v {
			t.Errorf("metadata[%s] = %v, want %v", k, meta[k], v)
		}
	}
	if attempts, ok := meta["route_attempts"].([]any); !ok || len(attempts) != 1 {
		t.Errorf("route_attempts = %v", meta["route_attempts"])
	}
}
