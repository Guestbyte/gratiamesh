// Package server wires the GratiaMesh HTTP router, OpenAPI builder and the
// startup sequence (DB bootstrap, object storage init, background jobs).
//
// Route registration is split by domain across routes_*.go files. server.go
// owns only the lifecycle: middleware setup, the registerRoute helper, the
// orchestrator setupRoutes(), and Run().
package server

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"gratia/internal/auth"
	"gratia/internal/db"
	"gratia/internal/docs"
	"gratia/internal/jobs"
	"gratia/internal/jobs/grpcserver"
	"gratia/internal/llmgateway"
	gratiamiddleware "gratia/internal/middleware"
	"gratia/internal/observability"
	"gratia/internal/roles"
	"gratia/internal/storage"
)

// Server bundles the chi router and the OpenAPI builder used to document
// every registered route.
type Server struct {
	router      *chi.Mux
	docs        *docs.Builder
	rateLimiter *gratiamiddleware.DynamicRateLimiter
}

// New constructs a fully-wired Server: middleware, tracing, OpenAPI builder
// and all domain routes are registered before returning.
func New() *Server {
	shutdown := observability.InitTracer(observability.ServiceName())
	_ = shutdown

	version := strings.TrimSpace(os.Getenv("GRATIA_VERSION"))
	if version == "" {
		version = strings.TrimSpace(os.Getenv("APP_VERSION"))
	}
	if version == "" {
		version = "dev"
	}

	builder := docs.NewBuilder("GratiaMesh API", version, docs.WithServer("/", "default"))
	builder.EnableBearerAuth()

	s := &Server{
		router:      chi.NewRouter(),
		docs:        builder,
		rateLimiter: gratiamiddleware.NewDynamicRateLimiter(context.Background()),
	}
	s.setupMiddleware()
	s.setupRoutes()
	return s
}

func (s *Server) setupMiddleware() {
	s.router.Use(middleware.RequestID)
	s.router.Use(middleware.RealIP)

	// Silenciar logs para health check, status del footer, endpoints de documentación
	// (/docs y sus assets de Swagger UI, /openapi.json) y polling del frontend que
	// se ejecuta en bucle cada pocos segundos (ready, dashboard, DLQ, sesión y branding).
	s.router.Use(gratiamiddleware.ConditionalLogger(
		middleware.Logger,
		"/health",
		"/api/v1/ready",
		"/api/v1/footer/status",
		"/docs",
		"/openapi.json",
		"/api/v1/dashboard",
		"/api/v1/admin/background-jobs",
		"/api/v1/auth/me",
		"/api/v1/branding",
	))

	s.router.Use(middleware.Recoverer)

	s.router.Use(gratiamiddleware.HTTPTracing)

	rateLimit := s.rateLimiter
	s.router.Use(rateLimit.Middleware)

	compress := gratiamiddleware.NewCompressionMiddleware()
	s.router.Use(compress)
}

// registerRoute wires a handler to the chi router and, if doc != nil, also
// records it in the OpenAPI builder. Failures to register the OpenAPI entry
// are logged but do not abort the boot — the route is still routable.
func (s *Server) registerRoute(method, path string, handler http.Handler, doc *docs.Route) {
	s.router.Method(method, path, handler)
	if doc == nil {
		return
	}

	entry := *doc
	entry.Method = method
	entry.Path = path
	if err := s.docs.RegisterRoute(entry); err != nil {
		log.Printf("openapi register failed for %s %s: %v", method, path, err)
	}
}

// setupRoutes orchestrates per-domain route registration. The order matches
// the original monolithic registration to avoid changing chi's pattern
// resolution for routes that share a prefix (e.g. /providers/keys before
// /providers/{name}).
func (s *Server) setupRoutes() {
	if err := db.Connect(); err != nil {
		log.Printf("Postgres connect: %v", err)
	}

	tokenSvc := auth.NewTokenService(os.Getenv("JWT_SECRET"))
	queries := db.New(db.Pool)
	deps := newRouteDeps(queries, tokenSvc)

	s.registerSystemRoutes()
	s.registerProviderRoutes(deps)
	s.registerAuthRoutes(deps)
	s.registerAgentRoutes(deps)
	s.registerLLMRoutes(deps)
	s.registerSettingsRoutes(deps)
	s.registerDashboardRoutes(deps)
	s.registerChatRoutes(deps)
	s.registerUserRoutes(deps)
	s.registerKnowledgeRoutes(deps)
	s.registerDatasourceRoutes(deps)
	s.registerToolRoutes(deps)
	s.registerAdminRoutes(deps)
}

// Router returns the underlying chi.Mux. Useful for tests and integration
// glue that needs to attach extra middleware before ListenAndServe.
func (s *Server) Router() *chi.Mux {
	return s.router
}

// Run blocks the goroutine until the HTTP server exits. It runs the DB
// readiness wait, applies pending migrations, initialises object storage
// with a bounded retry loop, backfills API keys, starts the job runner
// and finally serves traffic on $PORT (default 8080).
//
// When GRATIA_ROLE=worker the public HTTP listener is skipped (only the
// worker's gRPC/heartbeat endpoint remains, served by the gRPC server
// scheduled for R5). Jobs and the LLM gateway still come up.
func (s *Server) Run() {
	startedAt := time.Now()

	role, err := roles.FromEnv()
	if err != nil {
		log.Fatalf("roles: %v", err)
	}
	if role == roles.RoleAll {
		log.Printf("[boot] WARNING: GRATIA_ROLE=all (monolith). Set GRATIA_ROLE=api on api pods and GRATIA_ROLE=worker on worker pods. The all role will be removed in a future release.")
	}
	log.Printf("[boot] role=%s http=%t jobs=%t", role, role.IsAPI(), role.IsWorker())

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	if err := db.WaitForDatabase(ctx); err != nil {
		cancel()
		log.Fatalf("database: %v", err)
	}
	if err := db.RunMigrations(ctx); err != nil {
		cancel()
		log.Fatalf("database migrate: %v", err)
	}
	cancel()

	if err := db.Connect(); err != nil {
		log.Fatalf("database: %v", err)
	}
	defer db.Close()

	ctx = context.Background()
	var storageErr error
	for attempt := 1; attempt <= 30; attempt++ {
		storageErr = storage.InitFromEnv(ctx)
		if storageErr == nil {
			break
		}
		if attempt == 30 {
			log.Fatalf("object storage: %v", storageErr)
		}
		log.Printf("object storage init retry %d/30: %v", attempt, storageErr)
		time.Sleep(2 * time.Second)
	}
	queries := db.New(db.Pool)
	if err := auth.EnsureAllUsersHaveAPIKeys(ctx, queries); err != nil {
		log.Printf("api keys backfill: %v", err)
	}
	gateway := llmgateway.NewBifrostClient(llmgateway.BifrostHTTPBase())
	if role.IsWorker() {
		_ = jobs.StartRunner(ctx, queries, gateway)
	} else {
		log.Printf("[boot] role=api: background jobs runner disabled (worker pods only)")
	}
	jobs.ScheduleReconcileEvery(ctx, queries, 5*time.Minute)
	jobs.ScheduleKnowledgeS3SyncEvery(ctx, queries, 60*time.Second)
	jobs.ScheduleKnowledgeDriveSyncEvery(ctx, queries, 60*time.Second)
	jobs.ScheduleKnowledgeGitSyncEvery(ctx, queries, 60*time.Second)
	jobs.ScheduleKnowledgeWebSyncEvery(ctx, queries, 60*time.Second)
	jobs.ScheduleKnowledgeMicrosoft365SyncEvery(ctx, queries, 60*time.Second)

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	addr := ":" + port

	// Start background config reload for dynamic rate limiter (reads DB every 60s).
	if s.rateLimiter != nil {
		s.rateLimiter.StartReload(context.Background(), 60*time.Second)
	}

	if !role.IsAPI() {
		// Worker pod: skip the public HTTP listener and serve the gRPC
		// health + job-router service on GRPC_PORT (default 8081). The
		// gRPC port is what Kubernetes probes (and the api pod, post R6)
		// dial into; until the job-router RPC lands, only the standard
		// health check is available.
		grpcAddr := ":" + os.Getenv("GRPC_PORT")
		if grpcAddr == ":" {
			grpcAddr = ":8081"
		}
		grpcSrv := grpcserver.New(grpcAddr, nil)
		go func() {
			if err := grpcSrv.Serve(); err != nil {
				log.Printf("grpcserver: %v", err)
			}
		}()
		log.Printf("[boot] role=worker: HTTP listener disabled; gRPC server on %s, jobs runner active", grpcSrv.Addr())
		printStartupBanner("disabled", startedAt)
		select {}
	}

	printStartupBanner(addr, startedAt)
	if err := http.ListenAndServe(addr, s.router); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatalf("http listen: %v", err)
	}
}
