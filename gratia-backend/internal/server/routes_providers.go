package server

import (
	"net/http"

	"github.com/getkin/kin-openapi/openapi3"

	"gratia/internal/docs"
	"gratia/internal/handlers"
)

// registerProviderRoutes wires the Bifrost provider/model passthrough and the
// chat-completions proxy. These predate the /api/v1 prefix and live under /v1.
func (s *Server) registerProviderRoutes(deps routeDeps) {
	s.registerRoute(http.MethodGet, "/v1/providers", deps.withPerm("providers.manage")(http.HandlerFunc(handlers.ListProviders)), &docs.Route{
		Summary:     "Listado de providers",
		Description: "Recupera los providers registrados en Bifrost.",
		OperationID: "listProviders",
		Tags:        []string{"Providers"},
		Responses: map[int]docs.Response{
			http.StatusOK:         {Description: "Colecci?n de providers", Value: docs.GenericArray()},
			http.StatusBadGateway: docs.BifrostBadGateway(),
		},
	})

	s.registerRoute(http.MethodPost, "/v1/providers", deps.withPerm("providers.manage")(http.HandlerFunc(handlers.CreateProvider)), &docs.Route{
		Summary:     "Crear provider",
		Description: "Crea un nuevo provider custom en Bifrost.",
		OperationID: "createProvider",
		Tags:        []string{"Providers"},
		RequestBody: &docs.RequestBody{Description: "Configuraci?n completa del provider", Required: true, Value: docs.GenericObject()},
		Responses: map[int]docs.Response{
			http.StatusOK:         {Description: "Provider creado", Value: docs.GenericObject()},
			http.StatusBadGateway: docs.BifrostBadGateway(),
		},
	})

	s.registerRoute(http.MethodGet, "/v1/providers/keys", deps.withPerm("providers.manage")(http.HandlerFunc(handlers.ListAllProviderKeys)), &docs.Route{
		Summary:     "Listar keys de providers",
		Description: "Devuelve todas las API keys registradas en Bifrost.",
		OperationID: "listAllProviderKeys",
		Tags:        []string{"Providers"},
		Responses: map[int]docs.Response{
			http.StatusOK:         {Description: "Colecci?n de keys", Value: docs.GenericArray()},
			http.StatusBadGateway: docs.BifrostBadGateway(),
		},
	})

	providerParam := docs.PathParam("provider", "Identificador del provider")
	keyParam := docs.PathParam("key_id", "Identificador de la API key")

	s.registerRoute(http.MethodGet, "/v1/providers/{provider}/keys", deps.withPerm("providers.manage")(http.HandlerFunc(handlers.ListProviderKeys)), &docs.Route{
		Summary:     "Listar keys por provider",
		Description: "Obtiene las keys asociadas a un provider espec?fico.",
		OperationID: "listProviderKeys",
		Tags:        []string{"Providers"},
		Parameters:  openapi3.Parameters{providerParam},
		Responses: map[int]docs.Response{
			http.StatusOK:         {Description: "Colecci?n de keys", Value: docs.GenericArray()},
			http.StatusBadGateway: docs.BifrostBadGateway(),
		},
	})

	s.registerRoute(http.MethodPost, "/v1/providers/{provider}/keys", deps.withPerm("providers.manage")(http.HandlerFunc(handlers.CreateProviderKey)), &docs.Route{
		Summary:     "Crear key",
		Description: "Registra una nueva API key en Bifrost.",
		OperationID: "createProviderKey",
		Tags:        []string{"Providers"},
		Parameters:  openapi3.Parameters{providerParam},
		RequestBody: &docs.RequestBody{Description: "Payload de la key", Required: true, Value: docs.GenericObject()},
		Responses: map[int]docs.Response{
			http.StatusOK:         {Description: "Key creada", Value: docs.GenericObject()},
			http.StatusBadGateway: docs.BifrostBadGateway(),
		},
	})

	s.registerRoute(http.MethodGet, "/v1/providers/{provider}/keys/{key_id}", deps.withPerm("providers.manage")(http.HandlerFunc(handlers.GetProviderKey)), &docs.Route{
		Summary:     "Obtener key",
		Description: "Devuelve el detalle de una API key.",
		OperationID: "getProviderKey",
		Tags:        []string{"Providers"},
		Parameters:  openapi3.Parameters{providerParam, keyParam},
		Responses: map[int]docs.Response{
			http.StatusOK:         {Description: "Detalle de la key", Value: docs.GenericObject()},
			http.StatusNotFound:   {Description: "Key inexistente", Value: docs.ErrorSchema()},
			http.StatusBadGateway: docs.BifrostBadGateway(),
		},
	})

	s.registerRoute(http.MethodPut, "/v1/providers/{provider}/keys/{key_id}", deps.withPerm("providers.manage")(http.HandlerFunc(handlers.UpdateProviderKey)), &docs.Route{
		Summary:     "Actualizar key",
		Description: "Reemplaza la configuraci?n de una API key.",
		OperationID: "updateProviderKey",
		Tags:        []string{"Providers"},
		Parameters:  openapi3.Parameters{providerParam, keyParam},
		RequestBody: &docs.RequestBody{Description: "Payload completo de la key", Required: true, Value: docs.GenericObject()},
		Responses: map[int]docs.Response{
			http.StatusOK:         {Description: "Key actualizada", Value: docs.GenericObject()},
			http.StatusBadGateway: docs.BifrostBadGateway(),
		},
	})

	s.registerRoute(http.MethodDelete, "/v1/providers/{provider}/keys/{key_id}", deps.withPerm("providers.manage")(http.HandlerFunc(handlers.DeleteProviderKey)), &docs.Route{
		Summary:     "Eliminar key",
		Description: "Elimina una API key de Bifrost.",
		OperationID: "deleteProviderKey",
		Tags:        []string{"Providers"},
		Parameters:  openapi3.Parameters{providerParam, keyParam},
		Responses: map[int]docs.Response{
			http.StatusNoContent:  {Description: "Key eliminada"},
			http.StatusBadGateway: docs.BifrostBadGateway(),
		},
	})

	nameParam := docs.PathParam("name", "Nombre del provider")
	s.registerRoute(http.MethodGet, "/v1/providers/{name}", deps.withPerm("providers.manage")(http.HandlerFunc(handlers.GetProvider)), &docs.Route{
		Summary:     "Obtener provider",
		Description: "Devuelve la configuraci?n completa de un provider.",
		OperationID: "getProvider",
		Tags:        []string{"Providers"},
		Parameters:  openapi3.Parameters{nameParam},
		Responses: map[int]docs.Response{
			http.StatusOK:         {Description: "Detalle del provider", Value: docs.GenericObject()},
			http.StatusNotFound:   {Description: "Provider inexistente", Value: docs.ErrorSchema()},
			http.StatusBadGateway: docs.BifrostBadGateway(),
		},
	})

	s.registerRoute(http.MethodDelete, "/v1/providers/{name}", deps.withPerm("providers.manage")(http.HandlerFunc(handlers.DeleteProvider)), &docs.Route{
		Summary:     "Eliminar provider",
		Description: "Borra un provider registrado en Bifrost.",
		OperationID: "deleteProvider",
		Tags:        []string{"Providers"},
		Parameters:  openapi3.Parameters{nameParam},
		Responses: map[int]docs.Response{
			http.StatusNoContent:  {Description: "Provider eliminado"},
			http.StatusBadGateway: docs.BifrostBadGateway(),
		},
	})

	s.registerRoute(http.MethodPut, "/v1/providers/{name}", deps.withPerm("providers.manage")(http.HandlerFunc(handlers.UpdateProvider)), &docs.Route{
		Summary:     "Actualizar provider",
		Description: "Reemplaza la configuraci?n de un provider existente.",
		OperationID: "updateProvider",
		Tags:        []string{"Providers"},
		Parameters:  openapi3.Parameters{nameParam},
		RequestBody: &docs.RequestBody{Description: "Payload completo del provider", Required: true, Value: docs.GenericObject()},
		Responses: map[int]docs.Response{
			http.StatusOK:         {Description: "Provider actualizado", Value: docs.GenericObject()},
			http.StatusBadGateway: docs.BifrostBadGateway(),
		},
	})

	s.registerRoute(http.MethodGet, "/v1/models", deps.withPerm("providers.manage")(http.HandlerFunc(handlers.ListModels)), &docs.Route{
		Summary:     "Listar modelos",
		Description: "Lista de modelos disponibles seg?n Bifrost.",
		OperationID: "listModels",
		Tags:        []string{"Models"},
		Responses: map[int]docs.Response{
			http.StatusOK:         {Description: "Modelos", Value: docs.GenericObject()},
			http.StatusBadGateway: docs.BifrostBadGateway(),
		},
	})

	s.registerRoute(http.MethodGet, "/v1/models/base", deps.withPerm("providers.manage")(http.HandlerFunc(handlers.ListBaseModels)), &docs.Route{
		Summary:     "Listar modelos base",
		Description: "Modelos base soportados por la instalaci?n de Bifrost.",
		OperationID: "listBaseModels",
		Tags:        []string{"Models"},
		Responses: map[int]docs.Response{
			http.StatusOK:         {Description: "Modelos base", Value: docs.GenericObject()},
			http.StatusBadGateway: docs.BifrostBadGateway(),
		},
	})

	s.registerRoute(http.MethodPost, "/v1/chat/completions", deps.withChatPerm("chat.execute")(http.HandlerFunc(handlers.ChatCompletions)), &docs.Route{
		Summary:     "Proxy chat completions",
		Description: "Proxy OpenAI-compatible hacia Bifrost. Requiere Bearer JWT o API key de usuario (sl_*).",
		OperationID: "proxyChatCompletions",
		Tags:        []string{"Chat"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		RequestBody: &docs.RequestBody{Description: "Payload OpenAI chat", Required: true, Value: map[string]interface{}{}},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Respuesta del modelo", Value: docs.GenericObject()},
			http.StatusUnauthorized: {Description: "Token o API key inv?lidos", Value: docs.ErrorSchema()},
			http.StatusBadGateway:   docs.BifrostBadGateway(),
		},
	})

	s.registerRoute(http.MethodPost, "/v1/responses", deps.withChatPerm("chat.execute")(http.HandlerFunc(handlers.CreateResponse)), &docs.Route{
		Summary:     "Create response (OpenAI Responses API)",
		Description: "LLM passthrough via Bifrost or native agent execution. Bearer JWT or sl_* API key.",
		OperationID: "createResponse",
		Tags:        []string{"Responses"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		RequestBody: &docs.RequestBody{Description: "OpenAI Responses create payload", Required: true, Value: map[string]interface{}{}},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Completed response", Value: docs.GenericObject()},
			http.StatusUnauthorized: {Description: "Unauthorized", Value: docs.ErrorSchema()},
			http.StatusForbidden:    {Description: "Token quota exceeded", Value: docs.ErrorSchema()},
			http.StatusBadGateway:   docs.BifrostBadGateway(),
		},
	})

	respIDParam := docs.PathParam("id", "Response id")
	s.registerRoute(http.MethodGet, "/v1/responses/{id}", deps.withChatAuth(http.HandlerFunc(handlers.GetResponse)), &docs.Route{
		Summary:     "Get response",
		OperationID: "getResponse",
		Tags:        []string{"Responses"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{respIDParam},
		Responses: map[int]docs.Response{
			http.StatusOK:         {Description: "Response object", Value: docs.GenericObject()},
			http.StatusNotFound:   {Description: "Not found", Value: docs.ErrorSchema()},
			http.StatusBadGateway: docs.BifrostBadGateway(),
		},
	})
	s.registerRoute(http.MethodDelete, "/v1/responses/{id}", deps.withChatAuth(http.HandlerFunc(handlers.DeleteResponse)), &docs.Route{
		Summary:     "Delete response",
		OperationID: "deleteResponse",
		Tags:        []string{"Responses"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{respIDParam},
		Responses: map[int]docs.Response{
			http.StatusOK: {Description: "Deleted", Value: docs.GenericObject()},
		},
	})

	convIDParam := docs.PathParam("id", "Conversation id")
	s.registerRoute(http.MethodPost, "/v1/conversations", deps.withChatAuth(http.HandlerFunc(handlers.CreateConversation)), &docs.Route{
		Summary:     "Create conversation",
		OperationID: "createConversation",
		Tags:        []string{"Responses"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{
			http.StatusOK: {Description: "Conversation", Value: docs.GenericObject()},
		},
	})
	s.registerRoute(http.MethodGet, "/v1/conversations/{id}", deps.withChatAuth(http.HandlerFunc(handlers.GetConversation)), &docs.Route{
		Summary:     "Get conversation",
		OperationID: "getConversation",
		Tags:        []string{"Responses"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{convIDParam},
		Responses: map[int]docs.Response{
			http.StatusOK: {Description: "Conversation", Value: docs.GenericObject()},
		},
	})
	s.registerRoute(http.MethodDelete, "/v1/conversations/{id}", deps.withChatAuth(http.HandlerFunc(handlers.DeleteConversation)), &docs.Route{
		Summary:     "Delete conversation",
		OperationID: "deleteConversation",
		Tags:        []string{"Responses"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{convIDParam},
		Responses: map[int]docs.Response{
			http.StatusOK: {Description: "Deleted", Value: docs.GenericObject()},
		},
	})
}
