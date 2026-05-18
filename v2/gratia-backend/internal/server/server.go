package server

import (
	"io/fs"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	httpSwagger "github.com/swaggo/http-swagger"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"

	"gratia/internal/auth"
	"gratia/internal/db"
	"gratia/internal/docs"
	"gratia/internal/handlers"
	gratiamiddleware "gratia/internal/middleware"
	"gratia/internal/observability"
	"gratia/internal/static"
)

type Server struct {
	router *chi.Mux
	docs   *docs.Builder
}

func New() *Server {
	shutdown := observability.InitTracer("gratia-mesh")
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
		router: chi.NewRouter(),
		docs:   builder,
	}
	s.setupMiddleware()
	s.setupRoutes()
	return s
}

func (s *Server) setupMiddleware() {
	s.router.Use(middleware.RequestID)
	s.router.Use(middleware.RealIP)
	s.router.Use(middleware.Logger)
	s.router.Use(middleware.Recoverer)

	s.router.Use(otelhttp.NewMiddleware("gratia-mesh"))

	rateLimit := gratiamiddleware.NewRateLimiter(250, time.Minute)
	s.router.Use(rateLimit.Middleware)

	compress := gratiamiddleware.NewCompressionMiddleware()
	s.router.Use(compress)
}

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

func (s *Server) setupRoutes() {
	if err := db.Connect(); err != nil {
		log.Printf("Postgres connect: %v", err)
	}

	s.registerRoute(http.MethodGet, "/openapi.json", s.docs.JSONHandler(), nil)
	s.registerRoute(http.MethodGet, "/docs", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/docs/index.html", http.StatusTemporaryRedirect)
	}), nil)
	s.registerRoute(http.MethodGet, "/docs/*", httpSwagger.Handler(
		httpSwagger.URL("/openapi.json"),
		httpSwagger.DeepLinking(true),
	), nil)

	type healthResponse struct {
		Status  string `json:"status"`
		DB      string `json:"db,omitempty"`
		DBError string `json:"db_error,omitempty"`
	}

	s.registerRoute(http.MethodGet, "/health", http.HandlerFunc(handlers.Health), &docs.Route{
		Summary:     "Health check",
		Description: "Devuelve el estado del servicio y la conexión a PostgreSQL.",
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
		if r.URL.Path == "/openapi.json" || r.URL.Path == "/docs" || strings.HasPrefix(r.URL.Path, "/docs/") {
			return
		}
		if r.URL.Path == "/health" || r.URL.Path == "/api/" || strings.HasPrefix(r.URL.Path, "/api/") ||
			r.URL.Path == "/v1/" || strings.HasPrefix(r.URL.Path, "/v1/") ||
			r.URL.Path == "/raw/" || strings.HasPrefix(r.URL.Path, "/raw/") {
			return
		}
		fileServer.ServeHTTP(w, r)
	})

	s.registerRoute(http.MethodPost, "/raw/v1/chat/completions", http.HandlerFunc(handlers.ChatCompletions), &docs.Route{
		Summary:     "Proxy chat completions (raw)",
		Description: "Proxy OpenAI-compatible hacia Bifrost con soporte streaming.",
		OperationID: "proxyRawChatCompletions",
		Tags:        []string{"Chat"},
		RequestBody: &docs.RequestBody{Description: "Payload OpenAI chat", Required: true, Value: map[string]interface{}{}},
		Responses: map[int]docs.Response{
			http.StatusOK:         {Description: "Respuesta del modelo", Value: docs.GenericObject()},
			http.StatusBadGateway: {Description: "Error al contactar Bifrost", Value: docs.ErrorSchema()},
		},
	})

	s.registerRoute(http.MethodPost, "/v1/chat/completions", http.HandlerFunc(handlers.ChatCompletions), &docs.Route{
		Summary:     "Proxy chat completions",
		Description: "Alias OpenAI-compatible que reenvía a Bifrost.",
		OperationID: "proxyChatCompletions",
		Tags:        []string{"Chat"},
		RequestBody: &docs.RequestBody{Description: "Payload OpenAI chat", Required: true, Value: map[string]interface{}{}},
		Responses: map[int]docs.Response{
			http.StatusOK:         {Description: "Respuesta del modelo", Value: docs.GenericObject()},
			http.StatusBadGateway: {Description: "Error al contactar Bifrost", Value: docs.ErrorSchema()},
		},
	})

	s.registerRoute(http.MethodGet, "/v1/providers", http.HandlerFunc(handlers.ListProviders), &docs.Route{
		Summary:     "Listado de providers",
		Description: "Recupera los providers registrados en Bifrost.",
		OperationID: "listProviders",
		Tags:        []string{"Providers"},
		Responses: map[int]docs.Response{
			http.StatusOK:         {Description: "Colección de providers", Value: docs.GenericArray()},
			http.StatusBadGateway: {Description: "Error al contactar Bifrost", Value: docs.ErrorSchema()},
		},
	})

	s.registerRoute(http.MethodPost, "/v1/providers", http.HandlerFunc(handlers.CreateProvider), &docs.Route{
		Summary:     "Crear provider",
		Description: "Crea un nuevo provider custom en Bifrost.",
		OperationID: "createProvider",
		Tags:        []string{"Providers"},
		RequestBody: &docs.RequestBody{Description: "Configuración completa del provider", Required: true, Value: docs.GenericObject()},
		Responses: map[int]docs.Response{
			http.StatusOK:         {Description: "Provider creado", Value: docs.GenericObject()},
			http.StatusBadGateway: {Description: "Error al contactar Bifrost", Value: docs.ErrorSchema()},
		},
	})

	s.registerRoute(http.MethodGet, "/v1/providers/keys", http.HandlerFunc(handlers.ListAllProviderKeys), &docs.Route{
		Summary:     "Listar keys de providers",
		Description: "Devuelve todas las API keys registradas en Bifrost.",
		OperationID: "listAllProviderKeys",
		Tags:        []string{"Providers"},
		Responses: map[int]docs.Response{
			http.StatusOK:         {Description: "Colección de keys", Value: docs.GenericArray()},
			http.StatusBadGateway: {Description: "Error al contactar Bifrost", Value: docs.ErrorSchema()},
		},
	})

	providerParam := docs.PathParam("provider", "Identificador del provider")
	keyParam := docs.PathParam("key_id", "Identificador de la API key")

	s.registerRoute(http.MethodGet, "/v1/providers/{provider}/keys", http.HandlerFunc(handlers.ListProviderKeys), &docs.Route{
		Summary:     "Listar keys por provider",
		Description: "Obtiene las keys asociadas a un provider específico.",
		OperationID: "listProviderKeys",
		Tags:        []string{"Providers"},
		Parameters:  openapi3.Parameters{providerParam},
		Responses: map[int]docs.Response{
			http.StatusOK:         {Description: "Colección de keys", Value: docs.GenericArray()},
			http.StatusBadGateway: {Description: "Error al contactar Bifrost", Value: docs.ErrorSchema()},
		},
	})

	s.registerRoute(http.MethodPost, "/v1/providers/{provider}/keys", http.HandlerFunc(handlers.CreateProviderKey), &docs.Route{
		Summary:     "Crear key",
		Description: "Registra una nueva API key en Bifrost.",
		OperationID: "createProviderKey",
		Tags:        []string{"Providers"},
		Parameters:  openapi3.Parameters{providerParam},
		RequestBody: &docs.RequestBody{Description: "Payload de la key", Required: true, Value: docs.GenericObject()},
		Responses: map[int]docs.Response{
			http.StatusOK:         {Description: "Key creada", Value: docs.GenericObject()},
			http.StatusBadGateway: {Description: "Error al contactar Bifrost", Value: docs.ErrorSchema()},
		},
	})

	s.registerRoute(http.MethodGet, "/v1/providers/{provider}/keys/{key_id}", http.HandlerFunc(handlers.GetProviderKey), &docs.Route{
		Summary:     "Obtener key",
		Description: "Devuelve el detalle de una API key.",
		OperationID: "getProviderKey",
		Tags:        []string{"Providers"},
		Parameters:  openapi3.Parameters{providerParam, keyParam},
		Responses: map[int]docs.Response{
			http.StatusOK:         {Description: "Detalle de la key", Value: docs.GenericObject()},
			http.StatusNotFound:   {Description: "Key inexistente", Value: docs.ErrorSchema()},
			http.StatusBadGateway: {Description: "Error al contactar Bifrost", Value: docs.ErrorSchema()},
		},
	})

	s.registerRoute(http.MethodPut, "/v1/providers/{provider}/keys/{key_id}", http.HandlerFunc(handlers.UpdateProviderKey), &docs.Route{
		Summary:     "Actualizar key",
		Description: "Reemplaza la configuración de una API key.",
		OperationID: "updateProviderKey",
		Tags:        []string{"Providers"},
		Parameters:  openapi3.Parameters{providerParam, keyParam},
		RequestBody: &docs.RequestBody{Description: "Payload completo de la key", Required: true, Value: docs.GenericObject()},
		Responses: map[int]docs.Response{
			http.StatusOK:         {Description: "Key actualizada", Value: docs.GenericObject()},
			http.StatusBadGateway: {Description: "Error al contactar Bifrost", Value: docs.ErrorSchema()},
		},
	})

	s.registerRoute(http.MethodDelete, "/v1/providers/{provider}/keys/{key_id}", http.HandlerFunc(handlers.DeleteProviderKey), &docs.Route{
		Summary:     "Eliminar key",
		Description: "Elimina una API key de Bifrost.",
		OperationID: "deleteProviderKey",
		Tags:        []string{"Providers"},
		Parameters:  openapi3.Parameters{providerParam, keyParam},
		Responses: map[int]docs.Response{
			http.StatusNoContent:  {Description: "Key eliminada"},
			http.StatusBadGateway: {Description: "Error al contactar Bifrost", Value: docs.ErrorSchema()},
		},
	})

	nameParam := docs.PathParam("name", "Nombre del provider")
	s.registerRoute(http.MethodGet, "/v1/providers/{name}", http.HandlerFunc(handlers.GetProvider), &docs.Route{
		Summary:     "Obtener provider",
		Description: "Devuelve la configuración completa de un provider.",
		OperationID: "getProvider",
		Tags:        []string{"Providers"},
		Parameters:  openapi3.Parameters{nameParam},
		Responses: map[int]docs.Response{
			http.StatusOK:         {Description: "Detalle del provider", Value: docs.GenericObject()},
			http.StatusNotFound:   {Description: "Provider inexistente", Value: docs.ErrorSchema()},
			http.StatusBadGateway: {Description: "Error al contactar Bifrost", Value: docs.ErrorSchema()},
		},
	})

	s.registerRoute(http.MethodDelete, "/v1/providers/{name}", http.HandlerFunc(handlers.DeleteProvider), &docs.Route{
		Summary:     "Eliminar provider",
		Description: "Borra un provider registrado en Bifrost.",
		OperationID: "deleteProvider",
		Tags:        []string{"Providers"},
		Parameters:  openapi3.Parameters{nameParam},
		Responses: map[int]docs.Response{
			http.StatusNoContent:  {Description: "Provider eliminado"},
			http.StatusBadGateway: {Description: "Error al contactar Bifrost", Value: docs.ErrorSchema()},
		},
	})

	s.registerRoute(http.MethodPut, "/v1/providers/{name}", http.HandlerFunc(handlers.UpdateProvider), &docs.Route{
		Summary:     "Actualizar provider",
		Description: "Reemplaza la configuración de un provider existente.",
		OperationID: "updateProvider",
		Tags:        []string{"Providers"},
		Parameters:  openapi3.Parameters{nameParam},
		RequestBody: &docs.RequestBody{Description: "Payload completo del provider", Required: true, Value: docs.GenericObject()},
		Responses: map[int]docs.Response{
			http.StatusOK:         {Description: "Provider actualizado", Value: docs.GenericObject()},
			http.StatusBadGateway: {Description: "Error al contactar Bifrost", Value: docs.ErrorSchema()},
		},
	})

	s.registerRoute(http.MethodGet, "/v1/models", http.HandlerFunc(handlers.ListModels), &docs.Route{
		Summary:     "Listar modelos",
		Description: "Lista de modelos disponibles según Bifrost.",
		OperationID: "listModels",
		Tags:        []string{"Models"},
		Responses: map[int]docs.Response{
			http.StatusOK:         {Description: "Modelos", Value: docs.GenericObject()},
			http.StatusBadGateway: {Description: "Error al contactar Bifrost", Value: docs.ErrorSchema()},
		},
	})

	s.registerRoute(http.MethodGet, "/v1/models/base", http.HandlerFunc(handlers.ListBaseModels), &docs.Route{
		Summary:     "Listar modelos base",
		Description: "Modelos base soportados por la instalación de Bifrost.",
		OperationID: "listBaseModels",
		Tags:        []string{"Models"},
		Responses: map[int]docs.Response{
			http.StatusOK:         {Description: "Modelos base", Value: docs.GenericObject()},
			http.StatusBadGateway: {Description: "Error al contactar Bifrost", Value: docs.ErrorSchema()},
		},
	})

	tokenSvc := auth.NewTokenService(os.Getenv("JWT_SECRET"))
	queries := db.New(db.Pool)

	s.registerRoute(http.MethodPost, "/api/v1/auth/register", handlers.RegisterHandler(queries, tokenSvc), &docs.Route{
		Summary:     "Registrar usuario",
		Description: "Crea un nuevo usuario dentro de GratiaMesh.",
		OperationID: "registerUser",
		Tags:        []string{"Auth"},
		RequestBody: &docs.RequestBody{Description: "Credenciales y datos opcionales", Required: true, Value: &handlers.AuthRequest{}},
		Responses: map[int]docs.Response{
			http.StatusOK:         {Description: "Usuario registrado", Value: &handlers.AuthResponse{}},
			http.StatusBadRequest: {Description: "Solicitud inválida", Value: docs.ErrorSchema()},
			http.StatusConflict:   {Description: "Usuario existente", Value: docs.ErrorSchema()},
		},
	})

	s.registerRoute(http.MethodPost, "/api/v1/auth/login", handlers.LoginHandler(queries, tokenSvc), &docs.Route{
		Summary:     "Login",
		Description: "Autenticación de usuario y emisión de tokens.",
		OperationID: "loginUser",
		Tags:        []string{"Auth"},
		RequestBody: &docs.RequestBody{Description: "Credenciales de acceso", Required: true, Value: &handlers.AuthRequest{}},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Sesión iniciada", Value: &handlers.AuthResponse{}},
			http.StatusUnauthorized: {Description: "Credenciales inválidas", Value: docs.ErrorSchema()},
		},
	})

	s.registerRoute(http.MethodPost, "/api/v1/auth/logout", http.HandlerFunc(handlers.LogoutHandler), &docs.Route{
		Summary:     "Logout",
		Description: "Revoca la cookie de autenticación actual.",
		OperationID: "logoutUser",
		Tags:        []string{"Auth"},
		Responses: map[int]docs.Response{
			http.StatusOK: {Description: "Sesión cerrada", Value: docs.GenericObject()},
		},
	})

	withAuth := func(h http.Handler) http.Handler {
		return tokenSvc.Middleware(h)
	}

	s.registerRoute(http.MethodGet, "/api/v1/auth/me", withAuth(handlers.MeHandler(queries)), &docs.Route{
		Summary:     "Usuario autenticado",
		Description: "Devuelve los datos del usuario autenticado.",
		OperationID: "getCurrentUser",
		Tags:        []string{"Auth"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Datos del usuario", Value: docs.GenericObject()},
			http.StatusUnauthorized: {Description: "Sesión inválida", Value: docs.ErrorSchema()},
		},
	})

	agentIDParam := docs.PathParam("id", "Identificador del agente")

	s.registerRoute(http.MethodGet, "/api/v1/agents", withAuth(http.HandlerFunc(handlers.ListAgents)), &docs.Route{
		Summary:     "Listar agentes",
		Description: "Devuelve la lista paginada de agentes.",
		OperationID: "listAgents",
		Tags:        []string{"Agents"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Colección de agentes", Value: docs.GenericArray()},
			http.StatusUnauthorized: {Description: "Sesión inválida", Value: docs.ErrorSchema()},
		},
	})

	s.registerRoute(http.MethodPost, "/api/v1/agents/{id}/run", withAuth(http.HandlerFunc(handlers.RunAgent)), &docs.Route{
		Summary:     "Ejecutar agente",
		Description: "Ejecuta un turno del agente con memoria, tools y posible delegación a sub-agentes.",
		OperationID: "runAgent",
		Tags:        []string{"Agents"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{agentIDParam},
		RequestBody: &docs.RequestBody{Description: "Mensaje del usuario y sesión", Required: true, Value: docs.GenericObject()},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Respuesta del agente", Value: docs.GenericObject()},
			http.StatusUnauthorized: {Description: "Sesión inválida", Value: docs.ErrorSchema()},
		},
	})

	s.registerRoute(http.MethodPost, "/api/v1/agents", withAuth(http.HandlerFunc(handlers.CreateAgent)), &docs.Route{
		Summary:     "Crear agente",
		Description: "Crea un nuevo agente conversacional.",
		OperationID: "createAgent",
		Tags:        []string{"Agents"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		RequestBody: &docs.RequestBody{Description: "Definición del agente", Required: true, Value: &handlers.CreateAgentRequest{}},
		Responses: map[int]docs.Response{
			http.StatusCreated:      {Description: "Agente creado", Value: docs.GenericObject()},
			http.StatusBadRequest:   {Description: "Solicitud inválida", Value: docs.ErrorSchema()},
			http.StatusUnauthorized: {Description: "Sesión inválida", Value: docs.ErrorSchema()},
		},
	})

	s.registerRoute(http.MethodGet, "/api/v1/agents/{id}", withAuth(http.HandlerFunc(handlers.GetAgent)), &docs.Route{
		Summary:     "Obtener agente",
		Description: "Devuelve el detalle de un agente específico.",
		OperationID: "getAgent",
		Tags:        []string{"Agents"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{agentIDParam},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Detalle del agente", Value: docs.GenericObject()},
			http.StatusNotFound:     {Description: "Agente inexistente", Value: docs.ErrorSchema()},
			http.StatusUnauthorized: {Description: "Sesión inválida", Value: docs.ErrorSchema()},
		},
	})

	s.registerRoute(http.MethodPut, "/api/v1/agents/{id}", withAuth(http.HandlerFunc(handlers.UpdateAgent)), &docs.Route{
		Summary:     "Actualizar agente",
		Description: "Modifica la configuración de un agente existente.",
		OperationID: "updateAgent",
		Tags:        []string{"Agents"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{agentIDParam},
		RequestBody: &docs.RequestBody{Description: "Payload completo del agente", Required: true, Value: &handlers.UpdateAgentRequest{}},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Agente actualizado", Value: docs.GenericObject()},
			http.StatusBadRequest:   {Description: "Solicitud inválida", Value: docs.ErrorSchema()},
			http.StatusUnauthorized: {Description: "Sesión inválida", Value: docs.ErrorSchema()},
		},
	})

	s.registerRoute(http.MethodDelete, "/api/v1/agents/{id}", withAuth(http.HandlerFunc(handlers.DeleteAgent)), &docs.Route{
		Summary:     "Eliminar agente",
		Description: "Elimina un agente.",
		OperationID: "deleteAgent",
		Tags:        []string{"Agents"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{agentIDParam},
		Responses: map[int]docs.Response{
			http.StatusNoContent:    {Description: "Agente eliminado"},
			http.StatusUnauthorized: {Description: "Sesión inválida", Value: docs.ErrorSchema()},
		},
	})

	llmIDParam := docs.PathParam("id", "Identificador del LLM")
	s.registerRoute(http.MethodGet, "/api/v1/llm", withAuth(http.HandlerFunc(handlers.ListLLMs)), &docs.Route{
		Summary:     "Listar LLMs",
		Description: "Devuelve la lista de modelos de lenguaje configurados.",
		OperationID: "listLLMs",
		Tags:        []string{"LLMs"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Colección de LLMs", Value: docs.GenericArray()},
			http.StatusUnauthorized: {Description: "Sesión inválida", Value: docs.ErrorSchema()},
		},
	})

	s.registerRoute(http.MethodGet, "/api/v1/llm/{id}", withAuth(http.HandlerFunc(handlers.GetLLM)), &docs.Route{
		Summary:     "Obtener LLM",
		Description: "Devuelve el detalle de un modelo de lenguaje.",
		OperationID: "getLLM",
		Tags:        []string{"LLMs"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{llmIDParam},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Detalle del LLM", Value: docs.GenericObject()},
			http.StatusNotFound:     {Description: "LLM inexistente", Value: docs.ErrorSchema()},
			http.StatusUnauthorized: {Description: "Sesión inválida", Value: docs.ErrorSchema()},
		},
	})

	s.registerRoute(http.MethodPost, "/api/v1/llm", withAuth(http.HandlerFunc(handlers.CreateLLM)), &docs.Route{
		Summary:     "Crear LLM",
		Description: "Crea un nuevo modelo de lenguaje.",
		OperationID: "createLLM",
		Tags:        []string{"LLMs"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		RequestBody: &docs.RequestBody{Description: "Datos del LLM", Required: true, Value: &handlers.LLMRequest{}},
		Responses: map[int]docs.Response{
			http.StatusCreated:      {Description: "LLM creado", Value: docs.GenericObject()},
			http.StatusBadRequest:   {Description: "Solicitud inválida", Value: docs.ErrorSchema()},
			http.StatusUnauthorized: {Description: "Sesión inválida", Value: docs.ErrorSchema()},
		},
	})

	s.registerRoute(http.MethodPut, "/api/v1/llm/{id}", withAuth(http.HandlerFunc(handlers.UpdateLLM)), &docs.Route{
		Summary:     "Actualizar LLM",
		Description: "Modifica un modelo de lenguaje existente.",
		OperationID: "updateLLM",
		Tags:        []string{"LLMs"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{llmIDParam},
		RequestBody: &docs.RequestBody{Description: "Datos a actualizar", Required: true, Value: &handlers.LLMRequest{}},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "LLM actualizado", Value: docs.GenericObject()},
			http.StatusBadRequest:   {Description: "Solicitud inválida", Value: docs.ErrorSchema()},
			http.StatusUnauthorized: {Description: "Sesión inválida", Value: docs.ErrorSchema()},
		},
	})

	s.registerRoute(http.MethodDelete, "/api/v1/llm/{id}", withAuth(http.HandlerFunc(handlers.DeleteLLM)), &docs.Route{
		Summary:     "Eliminar LLM",
		Description: "Elimina un modelo de lenguaje.",
		OperationID: "deleteLLM",
		Tags:        []string{"LLMs"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{llmIDParam},
		Responses: map[int]docs.Response{
			http.StatusNoContent:    {Description: "LLM eliminado"},
			http.StatusConflict:     {Description: "En uso por agentes", Value: docs.ErrorSchema()},
			http.StatusUnauthorized: {Description: "Sesión inválida", Value: docs.ErrorSchema()},
		},
	})

	s.registerRoute(http.MethodPatch, "/api/v1/llm/{id}/enabled", withAuth(http.HandlerFunc(handlers.SetLLMEnabled)), &docs.Route{
		Summary:     "Activar/desactivar LLM",
		Description: "Toggle del estado enabled de un LLM.",
		OperationID: "setLLMEnabled",
		Tags:        []string{"LLMs"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{llmIDParam},
		RequestBody: &docs.RequestBody{Description: "{enabled: bool}", Required: true, Value: map[string]bool{}},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Estado actualizado", Value: docs.GenericObject()},
			http.StatusUnauthorized: {Description: "Sesión inválida", Value: docs.ErrorSchema()},
		},
	})

	s.registerRoute(http.MethodGet, "/api/v1/version", http.HandlerFunc(handlers.Version), &docs.Route{
		Summary:     "Versión del servicio",
		Description: "Devuelve la versión semántica del componente.",
		OperationID: "getVersion",
		Tags:        []string{"System"},
		Responses: map[int]docs.Response{
			http.StatusOK: {Description: "Versión actual", Value: docs.GenericObject()},
		},
	})

	s.registerRoute(http.MethodGet, "/api/v1/branding", http.HandlerFunc(handlers.GetBrandingPublic), &docs.Route{
		Summary:     "Branding público",
		Description: "Nombre de aplicación y URL de avatar para login y shell (sin autenticación).",
		OperationID: "getBrandingPublic",
		Tags:        []string{"Branding"},
		Responses: map[int]docs.Response{
			http.StatusOK: {Description: "Branding", Value: docs.GenericObject()},
		},
	})

	s.registerRoute(http.MethodGet, "/api/v1/branding/avatar", http.HandlerFunc(handlers.GetBrandingAvatar), &docs.Route{
		Summary:     "Avatar de sistema",
		Description: "Imagen de marca (PNG/JPEG/GIF/WebP) sin autenticación.",
		OperationID: "getBrandingAvatar",
		Tags:        []string{"Branding"},
		Responses: map[int]docs.Response{
			http.StatusOK:        {Description: "Bytes de imagen"},
			http.StatusNotFound:  {Description: "Sin avatar", Value: docs.ErrorSchema()},
		},
	})

	s.registerRoute(http.MethodGet, "/api/v1/app-settings", withAuth(http.HandlerFunc(handlers.GetAppSettings)), &docs.Route{
		Summary:     "Configuración de aplicación",
		Description: "Ajustes globales (solo admin).",
		OperationID: "getAppSettings",
		Tags:        []string{"Settings"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Settings", Value: docs.GenericObject()},
			http.StatusUnauthorized: {Description: "Sesión inválida", Value: docs.ErrorSchema()},
			http.StatusForbidden:    {Description: "Requiere admin", Value: docs.ErrorSchema()},
		},
	})

	s.registerRoute(http.MethodPatch, "/api/v1/app-settings", withAuth(http.HandlerFunc(handlers.PatchAppSettings)), &docs.Route{
		Summary:     "Actualizar configuración",
		Description: "Parcial: nombre, log level, concurrencia, chunks, rate limit (solo admin).",
		OperationID: "patchAppSettings",
		Tags:        []string{"Settings"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		RequestBody: &docs.RequestBody{Description: "Campos a actualizar", Required: true, Value: docs.GenericObject()},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Settings actualizados", Value: docs.GenericObject()},
			http.StatusUnauthorized: {Description: "Sesión inválida", Value: docs.ErrorSchema()},
			http.StatusForbidden:    {Description: "Requiere admin", Value: docs.ErrorSchema()},
		},
	})

	s.registerRoute(http.MethodPost, "/api/v1/app-settings/branding/avatar", withAuth(http.HandlerFunc(handlers.PostBrandingAvatar)), &docs.Route{
		Summary:     "Subir avatar de sistema",
		Description: "PNG/JPEG/GIF/WebP, máx. 2 MB (solo admin).",
		OperationID: "postBrandingAvatar",
		Tags:        []string{"Settings"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Settings con avatar", Value: docs.GenericObject()},
			http.StatusUnauthorized: {Description: "Sesión inválida", Value: docs.ErrorSchema()},
			http.StatusForbidden:    {Description: "Requiere admin", Value: docs.ErrorSchema()},
		},
	})

	s.registerRoute(http.MethodDelete, "/api/v1/app-settings/branding/avatar", withAuth(http.HandlerFunc(handlers.DeleteBrandingAvatar)), &docs.Route{
		Summary:     "Eliminar avatar de sistema",
		OperationID: "deleteBrandingAvatar",
		Tags:        []string{"Settings"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Avatar eliminado", Value: docs.GenericObject()},
			http.StatusUnauthorized: {Description: "Sesión inválida", Value: docs.ErrorSchema()},
			http.StatusForbidden:    {Description: "Requiere admin", Value: docs.ErrorSchema()},
		},
	})

	s.registerRoute(http.MethodGet, "/api/v1/ready", http.HandlerFunc(handlers.Ready), &docs.Route{
		Summary:     "Readiness check",
		Description: "Indica si el servicio está listo para recibir tráfico.",
		OperationID: "getReady",
		Tags:        []string{"System"},
		Responses: map[int]docs.Response{
			http.StatusOK:                {Description: "Listo", Value: docs.GenericObject()},
			http.StatusServiceUnavailable: {Description: "No listo", Value: docs.ErrorSchema()},
		},
	})

	s.registerRoute(http.MethodGet, "/api/v1/dashboard/stats", withAuth(http.HandlerFunc(handlers.DashboardStats)), &docs.Route{
		Summary:     "KPIs del dashboard",
		Description: "Estadísticas agregadas de la plataforma.",
		OperationID: "getDashboardStats",
		Tags:        []string{"Dashboard"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Estadísticas", Value: docs.GenericObject()},
			http.StatusUnauthorized: {Description: "Sesión inválida", Value: docs.ErrorSchema()},
		},
	})

	sessionIDParam := docs.PathParam("id", "Identificador de la sesión")
	s.registerRoute(http.MethodGet, "/api/v1/chat/sessions", withAuth(http.HandlerFunc(handlers.ListChatSessions)), &docs.Route{
		Summary:     "Listar sesiones de chat",
		Description: "Devuelve las sesiones de chat del usuario autenticado.",
		OperationID: "listChatSessions",
		Tags:        []string{"Chat"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Colección de sesiones", Value: docs.GenericArray()},
			http.StatusUnauthorized: {Description: "Sesión inválida", Value: docs.ErrorSchema()},
		},
	})

	s.registerRoute(http.MethodGet, "/api/v1/chat/sessions/{id}", withAuth(http.HandlerFunc(handlers.GetChatSession)), &docs.Route{
		Summary:     "Obtener sesión",
		Description: "Devuelve el detalle de una sesión de chat.",
		OperationID: "getChatSession",
		Tags:        []string{"Chat"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{sessionIDParam},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Detalle de sesión", Value: docs.GenericObject()},
			http.StatusNotFound:     {Description: "Sesión inexistente", Value: docs.ErrorSchema()},
			http.StatusUnauthorized: {Description: "Sesión inválida", Value: docs.ErrorSchema()},
		},
	})

	s.registerRoute(http.MethodDelete, "/api/v1/chat/sessions/{id}", withAuth(http.HandlerFunc(handlers.DeleteChatSession)), &docs.Route{
		Summary:     "Eliminar sesión",
		Description: "Elimina una sesión de chat y sus mensajes.",
		OperationID: "deleteChatSession",
		Tags:        []string{"Chat"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{sessionIDParam},
		Responses: map[int]docs.Response{
			http.StatusNoContent:    {Description: "Sesión eliminada"},
			http.StatusUnauthorized: {Description: "Sesión inválida", Value: docs.ErrorSchema()},
		},
	})

	s.registerRoute(http.MethodPatch, "/api/v1/chat/sessions/{id}", withAuth(http.HandlerFunc(handlers.PatchChatSession)), &docs.Route{
		Summary:     "Actualizar sesión",
		Description: "Modifica el título de una sesión de chat.",
		OperationID: "patchChatSession",
		Tags:        []string{"Chat"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{sessionIDParam},
		Responses: map[int]docs.Response{
			http.StatusNoContent:    {Description: "Sesión actualizada"},
			http.StatusUnauthorized: {Description: "Sesión inválida", Value: docs.ErrorSchema()},
		},
	})

	s.registerRoute(http.MethodGet, "/api/v1/chat/sessions/{id}/messages", withAuth(http.HandlerFunc(handlers.ListChatMessages)), &docs.Route{
		Summary:     "Listar mensajes",
		Description: "Devuelve los mensajes de una sesión de chat.",
		OperationID: "listChatMessages",
		Tags:        []string{"Chat"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{sessionIDParam},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Colección de mensajes", Value: docs.GenericArray()},
			http.StatusUnauthorized: {Description: "Sesión inválida", Value: docs.ErrorSchema()},
		},
	})

	s.registerRoute(http.MethodPost, "/api/v1/chat/sessions/{id}/messages", withAuth(http.HandlerFunc(handlers.PostChatMessage)), &docs.Route{
		Summary:     "Enviar mensaje",
		Description: "Añade un mensaje del usuario a la sesión.",
		OperationID: "postChatMessage",
		Tags:        []string{"Chat"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{sessionIDParam},
		Responses: map[int]docs.Response{
			http.StatusCreated:      {Description: "Mensaje creado", Value: docs.GenericObject()},
			http.StatusUnauthorized: {Description: "Sesión inválida", Value: docs.ErrorSchema()},
		},
	})

	s.registerRoute(http.MethodPost, "/api/v1/chat/sessions", withAuth(http.HandlerFunc(handlers.CreateChatSession)), &docs.Route{
		Summary:     "Crear sesión de chat",
		Description: "Inicia una nueva conversación con un agente.",
		OperationID: "createChatSession",
		Tags:        []string{"Chat"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		RequestBody: &docs.RequestBody{Description: "Agente y título opcional", Required: true, Value: docs.GenericObject()},
		Responses: map[int]docs.Response{
			http.StatusCreated:      {Description: "Sesión creada", Value: docs.GenericObject()},
			http.StatusUnauthorized: {Description: "Sesión inválida", Value: docs.ErrorSchema()},
		},
	})

	s.registerRoute(http.MethodGet, "/api/v1/chat/sessions/{id}", withAuth(http.HandlerFunc(handlers.GetChatSession)), &docs.Route{
		Summary:     "Obtener sesión",
		Description: "Devuelve el detalle de una sesión de chat.",
		OperationID: "getChatSession",
		Tags:        []string{"Chat"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{sessionIDParam},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Detalle de sesión", Value: docs.GenericObject()},
			http.StatusNotFound:     {Description: "Sesión inexistente", Value: docs.ErrorSchema()},
			http.StatusUnauthorized: {Description: "Sesión inválida", Value: docs.ErrorSchema()},
		},
	})

	userIDParam := docs.PathParam("id", "Identificador del usuario")
	s.registerRoute(http.MethodGet, "/api/v1/users", withAuth(http.HandlerFunc(handlers.ListUsers)), &docs.Route{
		Summary:     "Listar usuarios",
		Description: "Devuelve la lista de usuarios registrados.",
		OperationID: "listUsers",
		Tags:        []string{"Users"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Colección de usuarios", Value: docs.GenericArray()},
			http.StatusUnauthorized: {Description: "Sesión inválida", Value: docs.ErrorSchema()},
		},
	})

	s.registerRoute(http.MethodGet, "/api/v1/users/{id}", withAuth(http.HandlerFunc(handlers.GetUser)), &docs.Route{
		Summary:     "Obtener usuario",
		Description: "Devuelve el detalle de un usuario.",
		OperationID: "getUser",
		Tags:        []string{"Users"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{userIDParam},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Detalle de usuario", Value: docs.GenericObject()},
			http.StatusNotFound:     {Description: "Usuario inexistente", Value: docs.ErrorSchema()},
			http.StatusUnauthorized: {Description: "Sesión inválida", Value: docs.ErrorSchema()},
		},
	})

	s.registerRoute(http.MethodPut, "/api/v1/users/{id}", withAuth(http.HandlerFunc(handlers.UpdateUser)), &docs.Route{
		Summary:     "Actualizar usuario",
		Description: "Modifica los datos de un usuario.",
		OperationID: "updateUser",
		Tags:        []string{"Users"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{userIDParam},
		RequestBody: &docs.RequestBody{Description: "Datos a actualizar", Required: true, Value: docs.GenericObject()},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Usuario actualizado", Value: docs.GenericObject()},
			http.StatusBadRequest:   {Description: "Solicitud inválida", Value: docs.ErrorSchema()},
			http.StatusUnauthorized: {Description: "Sesión inválida", Value: docs.ErrorSchema()},
		},
	})

	s.registerRoute(http.MethodDelete, "/api/v1/users/{id}", withAuth(http.HandlerFunc(handlers.DeleteUser)), &docs.Route{
		Summary:     "Eliminar usuario",
		Description: "Elimina un usuario del sistema.",
		OperationID: "deleteUser",
		Tags:        []string{"Users"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{userIDParam},
		Responses: map[int]docs.Response{
			http.StatusNoContent:    {Description: "Usuario eliminado"},
			http.StatusUnauthorized: {Description: "Sesión inválida", Value: docs.ErrorSchema()},
		},
	})

	knowledgeIDParam := docs.PathParam("id", "Identificador del knowledge")
	s.registerRoute(http.MethodPost, "/api/v1/knowledge/upload", withAuth(http.HandlerFunc(handlers.UploadKnowledge)), &docs.Route{
		Summary:     "Subir knowledge",
		Description: "Sube un archivo, extrae texto con Tika, chunking y guarda.",
		OperationID: "uploadKnowledge",
		Tags:        []string{"Knowledge"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{
			http.StatusCreated:      {Description: "Knowledge procesado", Value: docs.GenericObject()},
			http.StatusUnauthorized: {Description: "Sesión inválida", Value: docs.ErrorSchema()},
		},
	})

	s.registerRoute(http.MethodPost, "/api/v1/knowledge/{id}/reindex", withAuth(http.HandlerFunc(handlers.ReindexKnowledge)), &docs.Route{
		Summary:     "Reindexar knowledge",
		Description: "Elimina chunks existentes y regenera desde extracted_text.",
		OperationID: "reindexKnowledge",
		Tags:        []string{"Knowledge"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{knowledgeIDParam},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Reindexado completado", Value: docs.GenericObject()},
			http.StatusUnauthorized: {Description: "Sesión inválida", Value: docs.ErrorSchema()},
		},
	})

	s.registerRoute(http.MethodGet, "/api/v1/knowledge", withAuth(http.HandlerFunc(handlers.ListKnowledge)), &docs.Route{
		Summary:     "Listar knowledge",
		Description: "Devuelve la lista de documentos knowledge.",
		OperationID: "listKnowledge",
		Tags:        []string{"Knowledge"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Colección de knowledge", Value: docs.GenericArray()},
			http.StatusUnauthorized: {Description: "Sesión inválida", Value: docs.ErrorSchema()},
		},
	})

	s.registerRoute(http.MethodPost, "/api/v1/knowledge", withAuth(http.HandlerFunc(handlers.CreateKnowledge)), &docs.Route{
		Summary:     "Crear knowledge",
		Description: "Crea un nuevo documento knowledge.",
		OperationID: "createKnowledge",
		Tags:        []string{"Knowledge"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		RequestBody: &docs.RequestBody{Description: "Datos del knowledge", Required: true, Value: docs.GenericObject()},
		Responses: map[int]docs.Response{
			http.StatusCreated:      {Description: "Knowledge creado", Value: docs.GenericObject()},
			http.StatusUnauthorized: {Description: "Sesión inválida", Value: docs.ErrorSchema()},
		},
	})

	s.registerRoute(http.MethodGet, "/api/v1/knowledge/{id}", withAuth(http.HandlerFunc(handlers.GetKnowledge)), &docs.Route{
		Summary:     "Obtener knowledge",
		Description: "Devuelve el detalle de un knowledge.",
		OperationID: "getKnowledge",
		Tags:        []string{"Knowledge"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{knowledgeIDParam},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Detalle de knowledge", Value: docs.GenericObject()},
			http.StatusNotFound:     {Description: "Knowledge inexistente", Value: docs.ErrorSchema()},
			http.StatusUnauthorized: {Description: "Sesión inválida", Value: docs.ErrorSchema()},
		},
	})

	s.registerRoute(http.MethodPut, "/api/v1/knowledge/{id}", withAuth(http.HandlerFunc(handlers.UpdateKnowledge)), &docs.Route{
		Summary:     "Actualizar knowledge",
		Description: "Modifica un knowledge existente.",
		OperationID: "updateKnowledge",
		Tags:        []string{"Knowledge"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{knowledgeIDParam},
		RequestBody: &docs.RequestBody{Description: "Datos a actualizar", Required: true, Value: docs.GenericObject()},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Knowledge actualizado", Value: docs.GenericObject()},
			http.StatusUnauthorized: {Description: "Sesión inválida", Value: docs.ErrorSchema()},
		},
	})

	s.registerRoute(http.MethodDelete, "/api/v1/knowledge/{id}", withAuth(http.HandlerFunc(handlers.DeleteKnowledge)), &docs.Route{
		Summary:     "Eliminar knowledge",
		Description: "Elimina un knowledge.",
		OperationID: "deleteKnowledge",
		Tags:        []string{"Knowledge"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{knowledgeIDParam},
		Responses: map[int]docs.Response{
			http.StatusNoContent:    {Description: "Knowledge eliminado"},
			http.StatusUnauthorized: {Description: "Sesión inválida", Value: docs.ErrorSchema()},
		},
	})

	datasourceIDParam := docs.PathParam("id", "Identificador del datasource")
	s.registerRoute(http.MethodGet, "/api/v1/datasources", withAuth(http.HandlerFunc(handlers.ListDatasources)), &docs.Route{
		Summary:     "Listar datasources",
		Description: "Devuelve la lista de datasources.",
		OperationID: "listDatasources",
		Tags:        []string{"Datasources"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Colección de datasources", Value: docs.GenericArray()},
			http.StatusUnauthorized: {Description: "Sesión inválida", Value: docs.ErrorSchema()},
		},
	})

	s.registerRoute(http.MethodPost, "/api/v1/datasources", withAuth(http.HandlerFunc(handlers.CreateDatasource)), &docs.Route{
		Summary:     "Crear datasource",
		Description: "Crea un nuevo datasource.",
		OperationID: "createDatasource",
		Tags:        []string{"Datasources"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		RequestBody: &docs.RequestBody{Description: "Datos del datasource", Required: true, Value: docs.GenericObject()},
		Responses: map[int]docs.Response{
			http.StatusCreated:      {Description: "Datasource creado", Value: docs.GenericObject()},
			http.StatusUnauthorized: {Description: "Sesión inválida", Value: docs.ErrorSchema()},
		},
	})

	s.registerRoute(http.MethodGet, "/api/v1/datasources/{id}", withAuth(http.HandlerFunc(handlers.GetDatasource)), &docs.Route{
		Summary:     "Obtener datasource",
		Description: "Devuelve el detalle de un datasource.",
		OperationID: "getDatasource",
		Tags:        []string{"Datasources"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{datasourceIDParam},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Detalle de datasource", Value: docs.GenericObject()},
			http.StatusNotFound:     {Description: "Datasource inexistente", Value: docs.ErrorSchema()},
			http.StatusUnauthorized: {Description: "Sesión inválida", Value: docs.ErrorSchema()},
		},
	})

	s.registerRoute(http.MethodPut, "/api/v1/datasources/{id}", withAuth(http.HandlerFunc(handlers.UpdateDatasource)), &docs.Route{
		Summary:     "Actualizar datasource",
		Description: "Modifica un datasource existente.",
		OperationID: "updateDatasource",
		Tags:        []string{"Datasources"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{datasourceIDParam},
		RequestBody: &docs.RequestBody{Description: "Datos a actualizar", Required: true, Value: docs.GenericObject()},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Datasource actualizado", Value: docs.GenericObject()},
			http.StatusUnauthorized: {Description: "Sesión inválida", Value: docs.ErrorSchema()},
		},
	})

	s.registerRoute(http.MethodDelete, "/api/v1/datasources/{id}", withAuth(http.HandlerFunc(handlers.DeleteDatasource)), &docs.Route{
		Summary:     "Eliminar datasource",
		Description: "Elimina un datasource.",
		OperationID: "deleteDatasource",
		Tags:        []string{"Datasources"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{datasourceIDParam},
		Responses: map[int]docs.Response{
			http.StatusNoContent:    {Description: "Datasource eliminado"},
			http.StatusUnauthorized: {Description: "Sesión inválida", Value: docs.ErrorSchema()},
		},
	})

	s.registerRoute(http.MethodGet, "/metrics", http.HandlerFunc(handlers.Metrics), &docs.Route{
		Summary:     "Prometheus metrics",
		Description: "Métricas básicas del servicio en formato Prometheus.",
		OperationID: "getMetrics",
		Tags:        []string{"System"},
		Responses: map[int]docs.Response{
			http.StatusOK: {Description: "Métricas Prometheus", Value: docs.GenericObject()},
		},
	})

	dlqIDParam := docs.PathParam("id", "Identificador del job fallido")
	s.registerRoute(http.MethodGet, "/api/v1/admin/dlq", withAuth(http.HandlerFunc(handlers.ListDLQ)), &docs.Route{
		Summary:     "Listar DLQ",
		Description: "Devuelve los jobs fallidos (Dead Letter Queue).",
		OperationID: "listDLQ",
		Tags:        []string{"Admin"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Colección de jobs fallidos", Value: docs.GenericObject()},
			http.StatusUnauthorized: {Description: "Sesión inválida", Value: docs.ErrorSchema()},
		},
	})

	s.registerRoute(http.MethodGet, "/api/v1/admin/dlq/{id}", withAuth(http.HandlerFunc(handlers.GetDLQItem)), &docs.Route{
		Summary:     "Obtener job fallido",
		Description: "Devuelve el detalle de un job en DLQ.",
		OperationID: "getDLQItem",
		Tags:        []string{"Admin"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{dlqIDParam},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Detalle del job", Value: docs.GenericObject()},
			http.StatusNotFound:     {Description: "Job no encontrado", Value: docs.ErrorSchema()},
			http.StatusUnauthorized: {Description: "Sesión inválida", Value: docs.ErrorSchema()},
		},
	})

	s.registerRoute(http.MethodPost, "/api/v1/admin/dlq/{id}/retry", withAuth(http.HandlerFunc(handlers.RetryDLQItem)), &docs.Route{
		Summary:     "Reintentar job",
		Description: "Marca un job fallido para reintento.",
		OperationID: "retryDLQItem",
		Tags:        []string{"Admin"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{dlqIDParam},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Job marcado para reintento", Value: docs.GenericObject()},
			http.StatusUnauthorized: {Description: "Sesión inválida", Value: docs.ErrorSchema()},
		},
	})

	s.registerRoute(http.MethodDelete, "/api/v1/admin/dlq/{id}", withAuth(http.HandlerFunc(handlers.DeleteDLQItem)), &docs.Route{
		Summary:     "Eliminar job fallido",
		Description: "Elimina un job de la DLQ.",
		OperationID: "deleteDLQItem",
		Tags:        []string{"Admin"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{dlqIDParam},
		Responses: map[int]docs.Response{
			http.StatusNoContent:    {Description: "Job eliminado"},
			http.StatusUnauthorized: {Description: "Sesión inválida", Value: docs.ErrorSchema()},
		},
	})
}

func (s *Server) Router() *chi.Mux {
	return s.router
}

func (s *Server) Run() {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	addr := ":" + port
	log.Printf("GratiaMesh v2 on %s", addr)
	log.Fatal(http.ListenAndServe(addr, s.router))
}
