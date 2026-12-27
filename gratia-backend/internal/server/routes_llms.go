package server

import (
	"net/http"

	"github.com/getkin/kin-openapi/openapi3"

	"gratia/internal/docs"
	"gratia/internal/handlers"
)

// registerLLMRoutes wires the LLM CRUD + usage + enable toggle endpoints
// under /api/v1/llm. /usage is intentionally undocumented in OpenAPI to
// match the previous implementation.
func (s *Server) registerLLMRoutes(deps routeDeps) {
	llmIDParam := docs.PathParam("id", "Identificador del LLM")

	// Literal path before /api/v1/llm/{id}: otherwise chi treats "test-connection" as {id}
	// and POST returns 405 (Allow: GET, PUT, DELETE).
	s.registerRoute(http.MethodPost, "/api/v1/llm/test-connection", deps.withPerm("llms.update")(http.HandlerFunc(handlers.TestLLMConnection)), &docs.Route{
		Summary:     "Test LLM connection",
		Description: "Syncs credentials to Bifrost and runs a minimal chat or embedding request without persisting.",
		OperationID: "testLLMConnection",
		Tags:        []string{"LLMs"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		RequestBody: &docs.RequestBody{Description: "LLM id and/or inline credentials", Required: true, Value: &handlers.LLMTestConnectionRequest{}},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Probe result (success true/false)", Value: &handlers.LLMTestConnectionResponse{}},
			http.StatusBadRequest:   docs.BadRequest(),
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})

	s.registerRoute(http.MethodGet, "/api/v1/llm/catalog", deps.withPerm("llms.read")(http.HandlerFunc(handlers.ListLLMCatalog)), &docs.Route{
		Summary:     "Upstream LLM catalog",
		Description: "Lists upstream models from Bifrost with Gratia guidance overlay.",
		OperationID: "listLLMCatalog",
		Tags:        []string{"LLMs"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Catalog page", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})

	s.registerRoute(http.MethodGet, "/api/v1/llm/catalog/entry", deps.withPerm("llms.read")(http.HandlerFunc(handlers.GetLLMCatalogEntry)), &docs.Route{
		Summary:     "Upstream LLM catalog entry",
		Description: "Returns one upstream model enriched with Gratia guidance.",
		OperationID: "getLLMCatalogEntry",
		Tags:        []string{"LLMs"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Catalog entry", Value: docs.GenericObject()},
			http.StatusBadRequest:   docs.BadRequest(),
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})

	s.registerRoute(http.MethodGet, "/api/v1/llm/recommendations", deps.withPerm("llms.read")(http.HandlerFunc(handlers.ListLLMRecommendations)), &docs.Route{
		Summary:     "LLM use-case recommendations",
		Description: "Curated use-case to model matrix maintained by GratiaMesh.",
		OperationID: "listLLMRecommendations",
		Tags:        []string{"LLMs"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Recommendation matrix", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})

	s.registerRoute(http.MethodGet, "/api/v1/llm/sync-status", deps.withPerm("llms.read")(http.HandlerFunc(handlers.ListLLMSyncStatus)), &docs.Route{
		Summary:     "LLM Bifrost sync status",
		Description: "Read-only mirror of gratia.llms sync state to Bifrost.",
		OperationID: "listLLMSyncStatus",
		Tags:        []string{"LLMs"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Sync rows", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})

	s.registerRoute(http.MethodPost, "/api/v1/llm/reconcile", deps.withPerm("llms.update")(http.HandlerFunc(handlers.ReconcileLLMs)), &docs.Route{
		Summary:     "Enqueue Bifrost reconcile",
		Description: "Queues ReconcileBifrostJob to mirror gratia.llms into Bifrost.",
		OperationID: "reconcileLLMs",
		Tags:        []string{"LLMs"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Job queued", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})

	s.registerRoute(http.MethodGet, "/api/v1/llm/analyze", deps.withPerm("llms.read")(http.HandlerFunc(handlers.AnalyzeLLM)), &docs.Route{
		Summary:     "Analyze registered LLM",
		Description: "Structured use-case suggestions for a gratia.llms row.",
		OperationID: "analyzeLLM",
		Tags:        []string{"LLMs"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Analysis", Value: docs.GenericObject()},
			http.StatusBadRequest:   docs.BadRequest(),
			http.StatusNotFound:     {Description: "LLM not found", Value: docs.ErrorSchema()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})

	s.registerRoute(http.MethodGet, "/api/v1/llm/providers", deps.withPerm("llms.read")(http.HandlerFunc(handlers.ListLLMProviders)), &docs.Route{
		Summary:     "List LLM provider credentials",
		Description: "Declarative upstream providers with shared API keys for gratia.llms.",
		OperationID: "listLLMProviders",
		Tags:        []string{"LLMs"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Provider rows", Value: docs.GenericArray()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})

	s.registerRoute(http.MethodPost, "/api/v1/llm/providers", deps.withPerm("providers.manage")(http.HandlerFunc(handlers.CreateLLMProvider)), &docs.Route{
		Summary:     "Create LLM provider credential",
		Description: "Stores shared upstream API key used when gratia.llms.api_key is empty.",
		OperationID: "createLLMProvider",
		Tags:        []string{"LLMs"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		RequestBody: &docs.RequestBody{Description: "Provider credential", Required: true, Value: &handlers.LLMProviderRequest{}},
		Responses: map[int]docs.Response{
			http.StatusCreated:      {Description: "Provider created", Value: docs.GenericObject()},
			http.StatusBadRequest:   docs.BadRequest(),
			http.StatusConflict:     {Description: "Name already exists", Value: docs.ErrorSchema()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})

	providerIDParam := docs.PathParam("id", "Identificador del LLM provider")

	s.registerRoute(http.MethodGet, "/api/v1/llm/providers/{id}", deps.withPerm("llms.read")(http.HandlerFunc(handlers.GetLLMProvider)), &docs.Route{
		Summary:     "Get LLM provider credential",
		OperationID: "getLLMProvider",
		Tags:        []string{"LLMs"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{providerIDParam},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Provider row", Value: docs.GenericObject()},
			http.StatusNotFound:     {Description: "Not found", Value: docs.ErrorSchema()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})

	s.registerRoute(http.MethodPut, "/api/v1/llm/providers/{id}", deps.withPerm("providers.manage")(http.HandlerFunc(handlers.UpdateLLMProvider)), &docs.Route{
		Summary:     "Update LLM provider credential",
		OperationID: "updateLLMProvider",
		Tags:        []string{"LLMs"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{providerIDParam},
		RequestBody: &docs.RequestBody{Description: "Provider fields", Required: true, Value: &handlers.LLMProviderRequest{}},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Provider updated", Value: docs.GenericObject()},
			http.StatusBadRequest:   docs.BadRequest(),
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})

	s.registerRoute(http.MethodDelete, "/api/v1/llm/providers/{id}", deps.withPerm("providers.manage")(http.HandlerFunc(handlers.DeleteLLMProvider)), &docs.Route{
		Summary:     "Delete LLM provider credential",
		OperationID: "deleteLLMProvider",
		Tags:        []string{"LLMs"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{providerIDParam},
		Responses: map[int]docs.Response{
			http.StatusNoContent:    {Description: "Deleted"},
			http.StatusConflict:     {Description: "LLMs still reference provider", Value: docs.ErrorSchema()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})

	s.registerRoute(http.MethodPost, "/api/v1/llm/providers/{id}/test", deps.withPerm("llms.update")(http.HandlerFunc(handlers.TestLLMProviderConnection)), &docs.Route{
		Summary:     "Test LLM provider credential",
		Description: "Runs a minimal probe through Bifrost using the provider's shared credential (no persistence).",
		OperationID: "testLLMProvider",
		Tags:        []string{"LLMs"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{providerIDParam},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Probe result (success true/false)", Value: &handlers.LLMTestConnectionResponse{}},
			http.StatusNotFound:     {Description: "Not found", Value: docs.ErrorSchema()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})

	s.registerRoute(http.MethodGet, "/api/v1/llm", deps.withPerm("llms.read")(http.HandlerFunc(handlers.ListLLMs)), &docs.Route{
		Summary:     "Listar LLMs",
		Description: "Devuelve la lista de modelos de lenguaje configurados.",
		OperationID: "listLLMs",
		Tags:        []string{"LLMs"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Colecci?n de LLMs", Value: docs.GenericArray()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})

	s.registerRoute(http.MethodGet, "/api/v1/llm/{id}", deps.withPerm("llms.read")(http.HandlerFunc(handlers.GetLLM)), &docs.Route{
		Summary:     "Obtener LLM",
		Description: "Devuelve el detalle de un modelo de lenguaje.",
		OperationID: "getLLM",
		Tags:        []string{"LLMs"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{llmIDParam},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Detalle del LLM", Value: docs.GenericObject()},
			http.StatusNotFound:     {Description: "LLM inexistente", Value: docs.ErrorSchema()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})

	s.registerRoute(http.MethodGet, "/api/v1/llm/{id}/usage", deps.withPerm("llms.read")(http.HandlerFunc(handlers.LLMUsage)), nil)
	s.registerRoute(http.MethodGet, "/api/v1/llm/{id}/references", deps.withPerm("llms.read")(http.HandlerFunc(handlers.LLMReferences)), nil)
	s.registerRoute(http.MethodGet, "/api/v1/llm/{id}/pool/health", deps.withPerm("llms.read")(http.HandlerFunc(handlers.LLMPoolHealth)), nil)
	s.registerRoute(http.MethodPost, "/api/v1/llm/{id}/pool/simulate", deps.withPerm("llms.read")(http.HandlerFunc(handlers.LLMPoolSimulate)), nil)
	s.registerRoute(http.MethodPost, "/api/v1/llm/{id}/pool/pin", deps.withPerm("llms.update")(http.HandlerFunc(handlers.LLMPoolPin)), nil)

	// Avatar endpoints. GET stays public (same rationale as agent avatars):
	// the chat UI renders model avatars without a token round-trip.
	s.registerRoute(http.MethodGet, "/api/v1/llm/{id}/avatar", http.HandlerFunc(handlers.GetLLMAvatar), nil)
	s.registerRoute(http.MethodPost, "/api/v1/llm/{id}/avatar", deps.withPerm("llms.update")(http.HandlerFunc(handlers.PostLLMAvatar)), nil)
	s.registerRoute(http.MethodDelete, "/api/v1/llm/{id}/avatar", deps.withPerm("llms.update")(http.HandlerFunc(handlers.DeleteLLMAvatar)), nil)

	s.registerRoute(http.MethodPost, "/api/v1/llm", deps.withPerm("llms.create")(http.HandlerFunc(handlers.CreateLLM)), &docs.Route{
		Summary:     "Crear LLM",
		Description: "Crea un nuevo modelo de lenguaje.",
		OperationID: "createLLM",
		Tags:        []string{"LLMs"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		RequestBody: &docs.RequestBody{Description: "Datos del LLM", Required: true, Value: &handlers.LLMRequest{}},
		Responses: map[int]docs.Response{
			http.StatusCreated:      {Description: "LLM creado", Value: docs.GenericObject()},
			http.StatusBadRequest:   docs.BadRequest(),
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})

	s.registerRoute(http.MethodPut, "/api/v1/llm/{id}", deps.withPerm("llms.update")(http.HandlerFunc(handlers.UpdateLLM)), &docs.Route{
		Summary:     "Actualizar LLM",
		Description: "Modifica un modelo de lenguaje existente.",
		OperationID: "updateLLM",
		Tags:        []string{"LLMs"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{llmIDParam},
		RequestBody: &docs.RequestBody{Description: "Datos a actualizar", Required: true, Value: &handlers.LLMRequest{}},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "LLM actualizado", Value: docs.GenericObject()},
			http.StatusBadRequest:   docs.BadRequest(),
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})

	s.registerRoute(http.MethodDelete, "/api/v1/llm/{id}", deps.withPerm("llms.delete")(http.HandlerFunc(handlers.DeleteLLM)), &docs.Route{
		Summary:     "Eliminar LLM",
		Description: "Elimina un modelo de lenguaje.",
		OperationID: "deleteLLM",
		Tags:        []string{"LLMs"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{llmIDParam},
		Responses: map[int]docs.Response{
			http.StatusNoContent:    {Description: "LLM eliminado"},
			http.StatusConflict:     {Description: "En uso por agentes", Value: docs.ErrorSchema()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})

	s.registerRoute(http.MethodPatch, "/api/v1/llm/{id}/enabled", deps.withPerm("llms.update")(http.HandlerFunc(handlers.SetLLMEnabled)), &docs.Route{
		Summary:     "Activar/desactivar LLM",
		Description: "Toggle del estado enabled de un LLM.",
		OperationID: "setLLMEnabled",
		Tags:        []string{"LLMs"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{llmIDParam},
		RequestBody: &docs.RequestBody{Description: "{enabled: bool}", Required: true, Value: map[string]bool{}},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Estado actualizado", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})
}
