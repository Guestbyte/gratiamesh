package server

import (
	"io/fs"
	"log"
	"net/http"
	"strings"

	"github.com/getkin/kin-openapi/openapi3"
	httpSwagger "github.com/swaggo/http-swagger"

	"gratia/internal/docs"
	"gratia/internal/handlers"
	"gratia/internal/skills"
	"gratia/internal/static"
)

// registerSystemRoutes wires the cross-cutting endpoints that do not belong
// to a domain: OpenAPI doc serving, the embedded SPA, /health, /metrics,
// /api/v1/version, /api/v1/ready and the public branding endpoints.
func (s *Server) registerSystemRoutes(deps routeDeps) {
	s.registerRoute(http.MethodGet, "/openapi.json", s.docs.JSONHandler(), nil)
	s.registerRoute(http.MethodGet, "/skills", http.HandlerFunc(skills.Serve), &docs.Route{
		Summary:     "Operator skill index",
		Description: "Public list of embedded Agent Skills for operating this instance.",
		OperationID: "listOperatorSkills",
		Tags:        []string{"System"},
		Responses: map[int]docs.Response{
			http.StatusOK: {Description: "Markdown index of skill files"},
		},
	})
	s.registerRoute(http.MethodGet, "/skills/*", http.HandlerFunc(skills.Serve), &docs.Route{
		Summary:     "Operator skill file",
		Description: "Public Agent Skill markdown for external agents. Version matches this binary.",
		OperationID: "getOperatorSkillFile",
		Tags:        []string{"System"},
		Responses: map[int]docs.Response{
			http.StatusOK:       {Description: "Skill file"},
			http.StatusNotFound: {Description: "Unknown skill path", Value: docs.ErrorSchema()},
		},
	})
	s.registerRoute(http.MethodGet, "/docs", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/docs/index.html", http.StatusTemporaryRedirect)
	}), nil)
	s.registerRoute(http.MethodGet, "/docs/*", httpSwagger.Handler(
		httpSwagger.URL("/openapi.json"),
		httpSwagger.DeepLinking(true),
	), nil)

	type healthResponse struct {
		Status string `json:"status"`
		DB     string `json:"db,omitempty"`
	}

	s.registerRoute(http.MethodGet, "/.well-known/security.txt", http.HandlerFunc(handlers.SecurityTxt), nil)

	s.registerRoute(http.MethodGet, "/livez", http.HandlerFunc(handlers.Livez), &docs.Route{
		Summary:     "Liveness check",
		Description: "Process is alive (no dependency checks). Used by Kubernetes liveness probes.",
		OperationID: "getLivez",
		Tags:        []string{"System"},
		Responses: map[int]docs.Response{
			http.StatusOK: {Description: "Alive", Value: docs.GenericObject()},
		},
	})

	s.registerRoute(http.MethodGet, "/health", http.HandlerFunc(handlers.Health), &docs.Route{
		Summary:     "Health check",
		Description: "Devuelve el estado del servicio y dependencias (PostgreSQL, storage, Bifrost).",
		OperationID: "getHealth",
		Tags:        []string{"System"},
		Responses: map[int]docs.Response{
			http.StatusOK: {Description: "Estado actual", Value: &healthResponse{}},
		},
	})

	staticFS, err := fs.Sub(static.DistFS, "web/dist")
	if err != nil {
		log.Printf("embed dist: %v", err)
	}
	fileServer := http.FileServer(http.FS(staticFS))
	s.router.Get("/*", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/openapi.json" || r.URL.Path == "/docs" || strings.HasPrefix(r.URL.Path, "/docs/") ||
			r.URL.Path == "/.well-known/security.txt" || r.URL.Path == "/skills" || strings.HasPrefix(r.URL.Path, "/skills/") {
			return
		}
		if r.URL.Path == "/health" || r.URL.Path == "/livez" || r.URL.Path == "/metrics" || r.URL.Path == "/api/" || strings.HasPrefix(r.URL.Path, "/api/") ||
			r.URL.Path == "/v1/" || strings.HasPrefix(r.URL.Path, "/v1/") {
			http.NotFound(w, r)
			return
		}
		if target, ok := legacyAdminUIRedirect(r.URL.Path); ok {
			if q := r.URL.RawQuery; q != "" {
				target = target + "?" + q
			}
			http.Redirect(w, r, target, http.StatusFound)
			return
		}
		if staticFS != nil && !staticAssetExists(staticFS, r.URL.Path) {
			if fb := spaIndexFallback(r.URL.Path); fb != "" && serveEmbeddedFile(w, staticFS, fb) {
				return
			}
			serveNotFoundPage(w, staticFS)
			return
		}
		fileServer.ServeHTTP(w, r)
	})

	s.registerRoute(http.MethodGet, "/api/v1/version", http.HandlerFunc(handlers.Version), &docs.Route{
		Summary:     "Versi?n del servicio",
		Description: "Devuelve la versi?n sem?ntica del componente.",
		OperationID: "getVersion",
		Tags:        []string{"System"},
		Responses: map[int]docs.Response{
			http.StatusOK: {Description: "Versi?n actual", Value: docs.GenericObject()},
		},
	})

	s.registerRoute(http.MethodGet, "/api/v1/ready", http.HandlerFunc(handlers.Ready), &docs.Route{
		Summary:     "Readiness check",
		Description: "Indica si el servicio est? listo para recibir tr?fico.",
		OperationID: "getReady",
		Tags:        []string{"System"},
		Responses: map[int]docs.Response{
			http.StatusOK:                 {Description: "Listo", Value: docs.GenericObject()},
			http.StatusServiceUnavailable: {Description: "No listo", Value: docs.ErrorSchema()},
		},
	})

	s.registerRoute(http.MethodGet, "/metrics", s.metricsHandler, &docs.Route{
		Summary:     "Prometheus metrics",
		Description: "Métricas Prometheus. Auth: sesión/API key con metrics.view, o Bearer GRATIA_METRICS_SCRAPE_TOKEN.",
		OperationID: "getMetrics",
		Tags:        []string{"System"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Métricas Prometheus", Value: docs.GenericObject()},
			http.StatusUnauthorized: {Description: "No autenticado", Value: docs.ErrorSchema()},
			http.StatusForbidden:    {Description: "Sin metrics.view", Value: docs.ErrorSchema()},
		},
	})

	s.registerRoute(http.MethodGet, "/api/v1/embed/{channelID}/session", http.HandlerFunc(handlers.EmbedBootstrap(deps.queries, deps.tokenSvc)), &docs.Route{
		Summary:     "Mint embed guest session",
		Description: "Public bootstrap for /embed/{id} iframe (short-lived JWT).",
		OperationID: "embedBootstrap",
		Tags:        []string{"Channels"},
		Responses: map[int]docs.Response{
			http.StatusOK: {Description: "Guest token + agent metadata", Value: docs.GenericObject()},
		},
	})
	s.registerRoute(http.MethodPost, "/api/v1/embed/{channelID}/session", http.HandlerFunc(handlers.EmbedBootstrap(deps.queries, deps.tokenSvc)), nil)

	s.registerRoute(http.MethodGet, "/api/v1/branding", http.HandlerFunc(handlers.GetBrandingPublic), &docs.Route{
		Summary:     "Branding p?blico",
		Description: "Nombre de aplicaci?n y URL de avatar para login y shell (sin autenticaci?n).",
		OperationID: "getBrandingPublic",
		Tags:        []string{"Branding"},
		Responses: map[int]docs.Response{
			http.StatusOK: {Description: "Branding", Value: docs.GenericObject()},
		},
	})

	s.registerRoute(http.MethodGet, "/api/v1/branding/favicon", http.HandlerFunc(handlers.GetBrandingFavicon), &docs.Route{
		Summary:     "Favicon de sistema",
		Description: "Icono de marca para /app y login (sin autenticación).",
		OperationID: "getBrandingFavicon",
		Tags:        []string{"Branding"},
		Responses: map[int]docs.Response{
			http.StatusOK: {Description: "Bytes de imagen"},
		},
	})

	s.registerRoute(http.MethodGet, "/api/v1/branding/avatar", http.HandlerFunc(handlers.GetBrandingAvatar), &docs.Route{
		Summary:     "Avatar de sistema",
		Description: "Imagen de marca (PNG/JPEG/GIF/WebP) sin autenticaci?n.",
		OperationID: "getBrandingAvatar",
		Tags:        []string{"Branding"},
		Responses: map[int]docs.Response{
			http.StatusOK:       {Description: "Bytes de imagen"},
			http.StatusNotFound: {Description: "Sin avatar", Value: docs.ErrorSchema()},
		},
	})
}
