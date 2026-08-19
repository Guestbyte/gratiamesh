package server

import (
	"net/http"

	"github.com/getkin/kin-openapi/openapi3"

	"gratia/internal/docs"
	"gratia/internal/handlers"
)

func (s *Server) registerSandboxRoutes(deps routeDeps) {
	sandboxIDParam := docs.PathParam("id", "Identificador del sandbox")
	commandIDParam := docs.PathParam("commandId", "Identificador del comando")
	nameParam := docs.PathParam("name", "Nombre del sandbox")

	s.registerRoute(http.MethodGet, "/api/v1/sandboxes/by-name/{name}/published", handlers.MCPInternalKeyMiddleware(http.HandlerFunc(handlers.GetPublishedSandboxByName)), &docs.Route{
		Summary:     "Snapshot publicado del sandbox",
		Description: "Usado por el runner MCP (header X-Gratia-MCP-Key).",
		OperationID: "getPublishedSandboxByName",
		Tags:        []string{"Sandboxes"},
		Parameters:  openapi3.Parameters{nameParam},
		Responses: map[int]docs.Response{
			http.StatusOK:       {Description: "Snapshot JSON", Value: docs.GenericObject()},
			http.StatusNotFound: {Description: "Sandbox inexistente", Value: docs.ErrorSchema()},
		},
	})

	s.registerRoute(http.MethodGet, "/api/v1/sandboxes", deps.withAuth(http.HandlerFunc(handlers.ListSandboxes)), &docs.Route{
		Summary:     "Listar sandboxes",
		OperationID: "listSandboxes",
		Tags:        []string{"Sandboxes"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Colección de sandboxes", Value: docs.GenericArray()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})
	s.registerRoute(http.MethodPost, "/api/v1/sandboxes", deps.withAdmin(http.HandlerFunc(handlers.CreateSandbox)), &docs.Route{
		Summary:     "Crear sandbox",
		OperationID: "createSandbox",
		Tags:        []string{"Sandboxes"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		RequestBody: &docs.RequestBody{Required: true, Value: docs.GenericObject()},
		Responses: map[int]docs.Response{
			http.StatusCreated:      {Description: "Sandbox creado", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})
	s.registerRoute(http.MethodGet, "/api/v1/sandboxes/{id}", deps.withAuth(http.HandlerFunc(handlers.GetSandbox)), &docs.Route{
		Summary:     "Obtener sandbox",
		OperationID: "getSandbox",
		Tags:        []string{"Sandboxes"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{sandboxIDParam},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Detalle del sandbox", Value: docs.GenericObject()},
			http.StatusNotFound:     {Description: "Sandbox inexistente", Value: docs.ErrorSchema()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})
	s.registerRoute(http.MethodPut, "/api/v1/sandboxes/{id}", deps.withAdmin(http.HandlerFunc(handlers.UpdateSandbox)), &docs.Route{
		Summary:     "Actualizar sandbox",
		OperationID: "updateSandbox",
		Tags:        []string{"Sandboxes"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{sandboxIDParam},
		RequestBody: &docs.RequestBody{Required: true, Value: docs.GenericObject()},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Sandbox actualizado", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})
	s.registerRoute(http.MethodDelete, "/api/v1/sandboxes/{id}", deps.withAdmin(http.HandlerFunc(handlers.DeleteSandbox)), &docs.Route{
		Summary:     "Eliminar sandbox",
		OperationID: "deleteSandbox",
		Tags:        []string{"Sandboxes"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{sandboxIDParam},
		Responses: map[int]docs.Response{
			http.StatusNoContent:    {Description: "Sandbox eliminado"},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})
	s.registerRoute(http.MethodPost, "/api/v1/sandboxes/{id}/publish", deps.withAdmin(http.HandlerFunc(handlers.PublishSandbox)), &docs.Route{
		Summary:     "Publicar sandbox",
		Description: "Genera snapshot de comandos habilitados para el runner MCP.",
		OperationID: "publishSandbox",
		Tags:        []string{"Sandboxes"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{sandboxIDParam},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Sandbox publicado", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})
	s.registerRoute(http.MethodGet, "/api/v1/sandboxes/{id}/commands", deps.withAuth(http.HandlerFunc(handlers.ListSandboxCommands)), &docs.Route{
		Summary:     "Listar comandos del sandbox",
		OperationID: "listSandboxCommands",
		Tags:        []string{"Sandboxes"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{sandboxIDParam},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Comandos del sandbox", Value: docs.GenericArray()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})
	s.registerRoute(http.MethodPost, "/api/v1/sandboxes/{id}/commands", deps.withAdmin(http.HandlerFunc(handlers.CreateSandboxCommand)), &docs.Route{
		Summary:     "Crear comando sandbox",
		OperationID: "createSandboxCommand",
		Tags:        []string{"Sandboxes"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{sandboxIDParam},
		RequestBody: &docs.RequestBody{Required: true, Value: docs.GenericObject()},
		Responses: map[int]docs.Response{
			http.StatusCreated:      {Description: "Comando creado", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})
	s.registerRoute(http.MethodPut, "/api/v1/sandboxes/{id}/commands/{commandId}", deps.withAdmin(http.HandlerFunc(handlers.UpdateSandboxCommand)), &docs.Route{
		Summary:     "Actualizar comando sandbox",
		OperationID: "updateSandboxCommand",
		Tags:        []string{"Sandboxes"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{sandboxIDParam, commandIDParam},
		RequestBody: &docs.RequestBody{Required: true, Value: docs.GenericObject()},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Comando actualizado", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})
	s.registerRoute(http.MethodDelete, "/api/v1/sandboxes/{id}/commands/{commandId}", deps.withAdmin(http.HandlerFunc(handlers.DeleteSandboxCommand)), &docs.Route{
		Summary:     "Eliminar comando sandbox",
		OperationID: "deleteSandboxCommand",
		Tags:        []string{"Sandboxes"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{sandboxIDParam, commandIDParam},
		Responses: map[int]docs.Response{
			http.StatusNoContent:    {Description: "Comando eliminado"},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})
}
