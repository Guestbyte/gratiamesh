package server

import (
	"net/http"

	"github.com/getkin/kin-openapi/openapi3"

	"gratia/internal/docs"
	"gratia/internal/handlers"
)

// registerAgentVersionRoutes wires the agent versioning endpoints
// (docs/PLAN_AGENT_VERSIONING.md §3): history, publish, restore, draft.
func registerAgentVersionRoutes(s *Server, deps routeDeps, agentIDParam *openapi3.ParameterRef) {
	versionNumberParam := docs.PathParam("versionNumber", "Número de versión del agente")

	s.registerRoute(http.MethodGet, "/api/v1/agents/{id}/versions", deps.withPerm("agents.read")(http.HandlerFunc(handlers.ListAgentVersions)), &docs.Route{
		Summary:     "Historial de versiones del agente",
		Description: "Lista las versiones de configuración (newest-first) con agregados de eval por versión.",
		OperationID: "listAgentVersions",
		Tags:        []string{"Agents"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{agentIDParam},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Versiones + estado draft", Value: docs.GenericObject()},
			http.StatusNotFound:     {Description: "Agente inexistente", Value: docs.ErrorSchema()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})

	s.registerRoute(http.MethodGet, "/api/v1/agents/{id}/versions/{versionNumber}", deps.withPerm("agents.read")(http.HandlerFunc(handlers.GetAgentVersion)), &docs.Route{
		Summary:     "Detalle de una versión",
		Description: "Devuelve el config_snapshot completo de una versión.",
		OperationID: "getAgentVersion",
		Tags:        []string{"Agents"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{agentIDParam, versionNumberParam},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Versión con snapshot", Value: docs.GenericObject()},
			http.StatusNotFound:     {Description: "Versión inexistente", Value: docs.ErrorSchema()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})

	s.registerRoute(http.MethodPost, "/api/v1/agents/{id}/publish", deps.withPerm("agents.update")(http.HandlerFunc(handlers.PublishAgent)), &docs.Route{
		Summary:     "Publicar draft del agente",
		Description: "Aplica el draft pendiente al live y crea la siguiente versión. Respeta el hard gate de eval (409) salvo force=true.",
		OperationID: "publishAgent",
		Tags:        []string{"Agents"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{agentIDParam},
		RequestBody: &docs.RequestBody{Description: "Notas y force (opcionales)", Value: docs.GenericObject()},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Versión publicada", Value: docs.GenericObject()},
			http.StatusConflict:     {Description: "Sin draft o hard gate de eval", Value: docs.ErrorSchema()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})

	s.registerRoute(http.MethodPost, "/api/v1/agents/{id}/versions/{versionNumber}/restore", deps.withPerm("agents.update")(http.HandlerFunc(handlers.RestoreAgentVersion)), &docs.Route{
		Summary:     "Restaurar versión del agente",
		Description: "Aplica una versión previa al live creando una versión nueva (1-click rollback, no destructivo).",
		OperationID: "restoreAgentVersion",
		Tags:        []string{"Agents"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{agentIDParam, versionNumberParam},
		RequestBody: &docs.RequestBody{Description: "Notas y force (opcionales)", Value: docs.GenericObject()},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Versión restaurada", Value: docs.GenericObject()},
			http.StatusConflict:     {Description: "Ya está en live o hard gate de eval", Value: docs.ErrorSchema()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})

	s.registerRoute(http.MethodPut, "/api/v1/agents/{id}/draft", deps.withPerm("agents.update")(http.HandlerFunc(handlers.SaveAgentDraft)), &docs.Route{
		Summary:     "Guardar draft del agente",
		Description: "Guarda un draft pendiente sobre la fila del agente sin tocar el live.",
		OperationID: "saveAgentDraft",
		Tags:        []string{"Agents"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{agentIDParam},
		RequestBody: &docs.RequestBody{Description: "Snapshot del draft", Required: true, Value: docs.GenericObject()},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Draft guardado", Value: docs.GenericObject()},
			http.StatusBadRequest:   docs.BadRequest(),
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})

	s.registerRoute(http.MethodDelete, "/api/v1/agents/{id}/draft", deps.withPerm("agents.update")(http.HandlerFunc(handlers.DiscardAgentDraft)), &docs.Route{
		Summary:     "Descartar draft del agente",
		Description: "Elimina el draft pendiente (vuelve a == live).",
		OperationID: "discardAgentDraft",
		Tags:        []string{"Agents"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{agentIDParam},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Draft descartado", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})
}
