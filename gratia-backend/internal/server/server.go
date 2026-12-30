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
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"gratia/internal/auth"
	"gratia/internal/autoscaling"
	"gratia/internal/build"
	"gratia/internal/db"
	"gratia/internal/docs"
	"gratia/internal/jobs"
	"gratia/internal/jobs/grpcserver"
	"gratia/internal/knowledgesvc"
	"gratia/internal/llmgateway"
	"gratia/internal/metrics"
	gratiamiddleware "gratia/internal/middleware"
	"gratia/internal/observability"
	"gratia/internal/oidc"
	"gratia/internal/platformassist"
	"gratia/internal/rbac"
	"gratia/internal/roles"
	"gratia/internal/sandbox/workspace"
	"gratia/internal/storage"

	"github.com/google/uuid"
)

// Server bundles the chi router and the OpenAPI builder used to document
// every registered route.
type Server struct {
	router         *chi.Mux
	docs           *docs.Builder
	rateLimiter    *gratiamiddleware.DynamicRateLimiter
	metricsHandler http.Handler // /metrics with scrape-token or metrics.view
}

// New constructs a fully-wired Server: middleware, tracing, OpenAPI builder
// and all domain routes are registered before returning.
func New() *Server {
	shutdown := observability.InitTracer(observability.ServiceName())
	_ = shutdown

	builder := docs.NewBuilder("GratiaMesh API", build.ReleaseVersion(), docs.WithServer("/", "default"))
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
	s.router.Use(gratiamiddleware.SecurityHeaders)
	s.router.Use(gratiamiddleware.CORS)

	// Silenciar logs para health check, status del footer, endpoints de documentación
	// (/docs y sus assets de Swagger UI, /openapi.json) y polling del frontend que
	// se ejecuta en bucle cada pocos segundos (ready, dashboard, DLQ, sesión y branding).
	s.router.Use(gratiamiddleware.ConditionalLogger(
		middleware.Logger,
		"/health",
		"/livez",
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
	s.router.Use(gratiamiddleware.HTTPLoadSampler)
	s.router.Use(gratiamiddleware.RequireDatabase)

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
		log.Printf("Postgres connect: %v (API continues; will reconnect)", err)
	}

	tokenSvc, err := auth.NewTokenService(os.Getenv("JWT_SECRET"))
	if err != nil {
		log.Fatalf("auth token service: %v", err)
	}
	// PoolHandle tracks the live pool so late Connect() / bootstrap works.
	queries := db.New(db.PoolHandle())
	rbacSvc := rbac.Shared(queries)
	deps := newRouteDeps(queries, tokenSvc, rbacSvc)
	s.metricsHandler = newMetricsHandler(deps)

	s.registerSystemRoutes(deps)
	s.registerProviderRoutes(deps)
	s.registerAuthRoutes(deps)
	s.registerOIDCRoutes(deps)
	s.registerAgentRoutes(deps)
	s.registerLLMRoutes(deps)
	s.registerSettingsRoutes(deps)
	s.registerSetupRoutes(deps)
	s.registerDashboardRoutes(deps)
	s.registerPlaygroundRoutes(deps)
	s.registerChatRoutes(deps)
	s.registerUserRoutes(deps)
	s.registerRBACRoutes(deps)
	s.registerKnowledgeRoutes(deps)
	s.registerAgentMemoryRoutes(deps)
	s.registerDatasourceRoutes(deps)
	s.registerToolRoutes(deps)
	s.registerToolHTTPRoutes(deps)
	s.registerSandboxRoutes(deps)
	s.registerAdminRoutes(deps)
	s.registerEvalRoutes(deps)
	s.registerWebhookRoutes(deps)
	s.registerVaultRoutes(deps)
}

// Router returns the underlying chi.Mux. Useful for tests and integration
// glue that needs to attach extra middleware before ListenAndServe.
func (s *Server) Router() *chi.Mux {
	return s.router
}

// Run opens HTTP (api) or gRPC (worker) immediately. Postgres and object
// storage are best-effort at boot and reconnect in the background; only
// process config (GRATIA_ROLE, JWT_SECRET) is fatal. Handlers return 503
// while dependencies are down; /livez stays healthy for Kubernetes liveness.
func (s *Server) Run() {
	startedAt := time.Now()

	role, err := roles.FromEnv()
	if err != nil {
		log.Fatalf("[boot] FATAL: %v. Set GRATIA_ROLE=api on api pods and GRATIA_ROLE=worker on worker pods.", err)
	}
	log.Printf("[boot] role=%s http=%t jobs=%t", role, role.IsAPI(), role.IsWorker())

	ctx := context.Background()
	defer db.Close()

	// Never block the listener on external deps: recover in background.
	storage.StartReconnectLoop(ctx, 15*time.Second)
	db.StartBootstrapLoop(ctx, func() {
		s.startJobsAndSchedulers(ctx, role)
	})

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	addr := ":" + port

	if s.rateLimiter != nil {
		s.rateLimiter.StartReload(ctx, 60*time.Second)
	}

	if !role.IsAPI() {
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
		metricsAddr := metricsListenAddr()
		log.Printf("[boot] role=worker: gRPC on %s; metrics on %s", grpcSrv.Addr(), metricsAddr)
		printStartupBanner(metricsAddr+" (metrics)", startedAt)
		mux := http.NewServeMux()
		mux.Handle("/metrics", s.metricsHandler)
		mux.HandleFunc("/livez", func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("ok"))
		})
		if err := http.ListenAndServe(metricsAddr, mux); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("metrics listen: %v", err)
		}
		return
	}

	printStartupBanner(addr, startedAt)
	if err := http.ListenAndServe(addr, s.router); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatalf("http listen: %v", err)
	}
}

func (s *Server) startJobsAndSchedulers(ctx context.Context, role roles.Role) {
	queries := db.New(db.PoolHandle())
	if auth.ProductionEnv() {
		still, err := auth.DefaultAdminPasswordStillSet(ctx, queries)
		if err != nil {
			log.Fatalf("[boot] FATAL: cannot check default admin password: %v", err)
		}
		if still {
			log.Fatalf("[boot] FATAL: APP_ENV=%s and user root still uses password \"root\". Change that password, then restart.", os.Getenv("APP_ENV"))
		}
	}
	if err := auth.EnsureAllUsersHaveAPIKeys(ctx, queries); err != nil {
		log.Printf("api keys backfill: %v", err)
	}
	if err := knowledgesvc.BackfillMyDocumentsEmbeddings(ctx, uuid.NullUUID{}); err != nil {
		log.Printf("[boot] my documents embedding backfill: %v", err)
	}
	if err := platformassist.Ensure(ctx, queries); err != nil {
		log.Printf("platformassist ensure: %v", err)
	}
	if db.Pool != nil {
		metrics.StartDataMetricsRefresher(ctx, db.Pool)
		workspace.DefaultManager(queries).StartReaper(ctx)
	}
	gateway := llmgateway.NewBifrostClient(llmgateway.BifrostHTTPBase())
	if role.IsWorker() {
		_ = jobs.StartRunner(ctx, queries, gateway)
		log.Printf("[boot] role=worker: background jobs runner started")
	} else {
		log.Printf("[boot] role=api: background jobs runner disabled (worker pods only)")
	}
	if need, err := llmgateway.AnyProviderRequiresBifrost(ctx, queries); err != nil {
		log.Printf("[boot] bifrost reconcile: %v", err)
	} else if !need {
		log.Printf("[boot] ReconcileBifrostJob idle until an enabled provider uses upstream=bifrost")
	}
	jobs.ScheduleReconcileEvery(ctx, queries, 5*time.Minute)
	jobs.ScheduleAutoscaleEvery(ctx, queries, 30*time.Second)
	if role.IsAPI() {
		autoscaling.ScheduleAPILoadFlush(ctx, queries, 10*time.Second)
		oidc.StartStateReaper(ctx, queries)
	}
	jobs.ScheduleKnowledgeS3SyncEvery(ctx, queries, 60*time.Second)
	jobs.ScheduleKnowledgeDriveSyncEvery(ctx, queries, 60*time.Second)
	jobs.ScheduleKnowledgeGitSyncEvery(ctx, queries, 60*time.Second)
	jobs.ScheduleKnowledgeWebSyncEvery(ctx, queries, 60*time.Second)
	jobs.ScheduleKnowledgeMicrosoft365SyncEvery(ctx, queries, 60*time.Second)
	jobs.ScheduleKnowledgeAzureBlobSyncEvery(ctx, queries, 60*time.Second)
	jobs.ScheduleKnowledgeSFTPSyncEvery(ctx, queries, 60*time.Second)
	jobs.ScheduleKnowledgeRSSSyncEvery(ctx, queries, 60*time.Second)
	jobs.ScheduleConfigExportEvery(ctx, queries, 60*time.Second)
	jobs.ScheduleEvalSuitesEvery(ctx, queries, 60*time.Second)
	jobs.ScheduleQualityCheckEvery(ctx, queries, 15*time.Minute)
	jobs.ScheduleAgentRoutinesEvery(ctx, queries, 60*time.Second)
}
