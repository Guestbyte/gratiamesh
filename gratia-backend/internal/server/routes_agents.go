package server

import (
	"net/http"

	"github.com/getkin/kin-openapi/openapi3"

	"gratia/internal/docs"
	"gratia/internal/handlers"
)

// registerAgentRoutes wires CRUD for agents plus avatar, run and tool
// assignment endpoints. The avatar GET intentionally stays public so the
// chat UI can render avatars without forcing a token round-trip.
func (s *Server) registerAgentRoutes(deps routeDeps) {
	agentIDParam := docs.PathParam("id", "Identificador del agente")

	s.registerRoute(http.MethodPost, "/api/v1/agents/estimate-cost", deps.withPerm("agents.read")(http.HandlerFunc(handlers.EstimateAgentCost)), &docs.Route{
		Summary: "Estimate agent cost per run", Description: "Non-binding projection using the administrator-maintained app_settings.model_prices table; no provider price feed is implied.",
		OperationID: "estimateAgentCost", Tags: []string{"Agents"}, Security: []openapi3.SecurityRequirement{docs.BearerRequirement()},
		RequestBody: &docs.RequestBody{Description: "Model, prompt and configured run/token caps", Required: true, Value: docs.GenericObject()},
		Responses:   map[int]docs.Response{http.StatusOK: {Description: "Estimate or explicit unavailable-pricing result", Value: docs.GenericObject()}, http.StatusBadRequest: docs.BadRequest(), http.StatusUnauthorized: docs.AuthRequired()},
	})

	s.registerRoute(http.MethodGet, "/api/v1/agents/sponsor-candidates", deps.withPerm("agents.update")(http.HandlerFunc(handlers.ListSponsorCandidates)), &docs.Route{
		Summary:     "Personas que pueden patrocinar un agente",
		Description: "Usuarios habilitados (id, email, nombre). No exige users.read.",
		OperationID: "listSponsorCandidates",
		Tags:        []string{"Agents"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Candidatos", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})

	s.registerRoute(http.MethodGet, "/api/v1/agents", deps.withPerm("agents.read")(http.HandlerFunc(handlers.ListAgents)), &docs.Route{
		Summary:     "Listar agentes",
		Description: "Devuelve la lista paginada de agentes.",
		OperationID: "listAgents",
		Tags:        []string{"Agents"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Colecci?n de agentes", Value: docs.GenericArray()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})

	s.registerRoute(http.MethodGet, "/api/v1/agents/by-indicator/{indicator}", deps.withPerm("agents.read")(http.HandlerFunc(handlers.GetAgentByIndicator)), &docs.Route{
		Summary:     "Obtener agente por indicator",
		Description: "Devuelve un agente buscado por su indicator (por ejemplo gratia-assistant).",
		OperationID: "getAgentByIndicator",
		Tags:        []string{"Agents"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{docs.PathParam("indicator", "Indicator del agente")},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Agente", Value: docs.GenericObject()},
			http.StatusNotFound:     {Description: "No existe", Value: docs.ErrorSchema()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})

	s.registerRoute(http.MethodGet, "/api/v1/platform/assistant", deps.withPerm("platform_assistant.use")(http.HandlerFunc(handlers.GetPlatformAssistantStatus)), &docs.Route{
		Summary:     "Estado del asistente de plataforma",
		Description: "Indica si el agente gratia-assistant está listo para operar. Requiere platform_assistant.use.",
		OperationID: "getPlatformAssistantStatus",
		Tags:        []string{"Platform"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Estado del asistente", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
			http.StatusForbidden:    {Description: "Sin permiso", Value: docs.ErrorSchema()},
		},
	})

	s.registerRoute(http.MethodPost, "/api/v1/agents/{id}/run", deps.withPerm("chat.execute")(http.HandlerFunc(handlers.RunAgent)), &docs.Route{
		Summary:     "Ejecutar agente",
		Description: "Ejecuta un turno del agente con memoria, tools y posible delegaci?n a sub-agentes. Con async=true devuelve 202 y run_id.",
		OperationID: "runAgent",
		Tags:        []string{"Agents"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{agentIDParam},
		RequestBody: &docs.RequestBody{Description: "Mensaje del usuario y sesi?n", Required: true, Value: docs.GenericObject()},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Respuesta del agente", Value: docs.GenericObject()},
			http.StatusAccepted:     {Description: "Ejecuci?n async encolada", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})

	s.registerRoute(http.MethodGet, "/api/v1/agent-runs", deps.withAuth(http.HandlerFunc(handlers.ListAgentRuns)), &docs.Route{
		Summary:     "Listar ejecuciones de agentes",
		Description: "Devuelve las ejecuciones del usuario autenticado, o de todos los usuarios con runs.read_all, paginadas y sin contenidos de entrada/salida. Filtros: user_id, agent_id, cost_center, mine.",
		OperationID: "listAgentRuns",
		Tags:        []string{"Agents"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Ejecuciones del usuario", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})

	s.registerRoute(http.MethodGet, "/api/v1/agent-runs/{id}/trace", deps.withAuth(http.HandlerFunc(handlers.GetAgentRunTrace)), &docs.Route{
		Summary:     "Traza de ejecuci?n de agente",
		Description: "Devuelve tools, knowledge hits y clasificaci?n de error de una ejecuci?n propia.",
		OperationID: "getAgentRunTrace",
		Tags:        []string{"Agents"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{docs.PathParam("id", "Identificador del agent run")},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Traza del run", Value: docs.GenericObject()},
			http.StatusNotFound:     {Description: "Run inexistente o sin acceso", Value: docs.ErrorSchema()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})

	s.registerRoute(http.MethodGet, "/api/v1/agent-runs/{id}", deps.withAuth(http.HandlerFunc(handlers.GetAgentRun)), &docs.Route{
		Summary:     "Estado de ejecuci?n async",
		Description: "Consulta el estado de un agent run encolado (pending/running/completed/failed).",
		OperationID: "getAgentRun",
		Tags:        []string{"Agents"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{docs.PathParam("id", "Identificador del agent run")},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Estado del run", Value: docs.GenericObject()},
			http.StatusNotFound:     {Description: "Run inexistente", Value: docs.ErrorSchema()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})

	s.registerRoute(http.MethodPost, "/api/v1/agents", deps.withPerm("agents.create")(http.HandlerFunc(handlers.CreateAgent)), &docs.Route{
		Summary:     "Crear agente",
		Description: "Crea un nuevo agente conversacional.",
		OperationID: "createAgent",
		Tags:        []string{"Agents"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		RequestBody: &docs.RequestBody{Description: "Definici?n del agente", Required: true, Value: &handlers.CreateAgentRequest{}},
		Responses: map[int]docs.Response{
			http.StatusCreated:      {Description: "Agente creado", Value: docs.GenericObject()},
			http.StatusBadRequest:   docs.BadRequest(),
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})

	s.registerRoute(http.MethodPost, "/api/v1/agents/{id}/sponsor", deps.withPerm("agents.update")(http.HandlerFunc(handlers.SetAgentSponsorHandler)), &docs.Route{
		Summary:     "Cambiar el sponsor del agente",
		Description: "Nombra a la persona accountable. No vuelve a activar un agente huérfano.",
		OperationID: "setAgentSponsor",
		Tags:        []string{"Agents"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{agentIDParam},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Agente", Value: docs.GenericObject()},
			http.StatusBadRequest:   docs.BadRequest(),
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})

	s.registerRoute(http.MethodGet, "/api/v1/agents/{id}", deps.withPerm("agents.read")(http.HandlerFunc(handlers.GetAgent)), &docs.Route{
		Summary:     "Obtener agente",
		Description: "Devuelve el detalle de un agente espec?fico.",
		OperationID: "getAgent",
		Tags:        []string{"Agents"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{agentIDParam},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Detalle del agente", Value: docs.GenericObject()},
			http.StatusNotFound:     {Description: "Agente inexistente", Value: docs.ErrorSchema()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})

	s.registerRoute(http.MethodPatch, "/api/v1/agents/{id}/enabled", deps.withPerm("agents.update")(http.HandlerFunc(handlers.SetAgentEnabledHandler)), nil)
	s.registerRoute(http.MethodGet, "/api/v1/agents/{id}/binding-health", deps.withPerm("agents.read")(http.HandlerFunc(handlers.GetAgentBindingHealth)), nil)
	s.registerRoute(http.MethodGet, "/api/v1/agents/{id}/effective-access", deps.withPerm("agents.read")(http.HandlerFunc(handlers.GetAgentEffectiveAccess)), nil)

	s.registerRoute(http.MethodPut, "/api/v1/agents/{id}", deps.withPerm("agents.update")(http.HandlerFunc(handlers.UpdateAgent)), &docs.Route{
		Summary:     "Actualizar agente",
		Description: "Modifica la configuraci?n de un agente existente.",
		OperationID: "updateAgent",
		Tags:        []string{"Agents"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{agentIDParam},
		RequestBody: &docs.RequestBody{Description: "Payload completo del agente", Required: true, Value: &handlers.UpdateAgentRequest{}},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Agente actualizado", Value: docs.GenericObject()},
			http.StatusBadRequest:   docs.BadRequest(),
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})

	s.registerRoute(http.MethodGet, "/api/v1/agents/{id}/avatar", http.HandlerFunc(handlers.GetAgentAvatar), nil)
	s.registerRoute(http.MethodPost, "/api/v1/agents/{id}/avatar", deps.withPerm("agents.update")(http.HandlerFunc(handlers.PostAgentAvatar)), nil)
	s.registerRoute(http.MethodDelete, "/api/v1/agents/{id}/avatar", deps.withPerm("agents.update")(http.HandlerFunc(handlers.DeleteAgentAvatar)), nil)

	s.registerRoute(http.MethodGet, "/api/v1/agents/{id}/channels", deps.withPerm("agents.read")(http.HandlerFunc(handlers.ListAgentChannels)), &docs.Route{
		Summary:     "List agent channels",
		Description: "API and web_embed channels for an agent.",
		OperationID: "listAgentChannels",
		Tags:        []string{"Agents"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{agentIDParam},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Channels", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})
	s.registerRoute(http.MethodPost, "/api/v1/agents/{id}/channels", deps.withPerm("agents.update")(http.HandlerFunc(handlers.CreateAgentChannel)), &docs.Route{
		Summary:     "Create agent channel",
		Description: "Create an api (ch_*) or web_embed channel.",
		OperationID: "createAgentChannel",
		Tags:        []string{"Agents"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{agentIDParam},
		RequestBody: &docs.RequestBody{Required: true, Value: docs.GenericObject()},
		Responses: map[int]docs.Response{
			http.StatusCreated:      {Description: "Created", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})
	s.registerRoute(http.MethodPatch, "/api/v1/agents/{id}/channels/{channelID}", deps.withPerm("agents.update")(http.HandlerFunc(handlers.UpdateAgentChannel)), nil)
	s.registerRoute(http.MethodPost, "/api/v1/agents/{id}/channels/{channelID}/rotate-key", deps.withPerm("agents.update")(http.HandlerFunc(handlers.RotateAgentChannelKey)), nil)
	s.registerRoute(http.MethodDelete, "/api/v1/agents/{id}/channels/{channelID}", deps.withPerm("agents.update")(http.HandlerFunc(handlers.DeleteAgentChannel)), nil)

	s.registerRoute(http.MethodDelete, "/api/v1/agents/{id}", deps.withPerm("agents.delete")(http.HandlerFunc(handlers.DeleteAgent)), &docs.Route{
		Summary:     "Eliminar agente",
		Description: "Elimina un agente.",
		OperationID: "deleteAgent",
		Tags:        []string{"Agents"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{agentIDParam},
		Responses: map[int]docs.Response{
			http.StatusNoContent:    {Description: "Agente eliminado"},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})

	s.registerRoute(http.MethodGet, "/api/v1/agents/{id}/tools", deps.withPerm("agents.read")(http.HandlerFunc(handlers.GetAgentTools)), &docs.Route{
		Summary:     "Listar tools de agente",
		Description: "Devuelve las herramientas asignadas a un agente.",
		OperationID: "getAgentTools",
		Tags:        []string{"Agents"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{agentIDParam},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Tools del agente", Value: docs.GenericArray()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})

	registerAgentVersionRoutes(s, deps, agentIDParam)

	s.registerRoute(http.MethodPut, "/api/v1/agents/{id}/tools", deps.withPerm("agents.update")(http.HandlerFunc(handlers.SetAgentTools)), &docs.Route{
		Summary:     "Asignar tools a agente",
		Description: "Establece la lista de herramientas que un agente puede utilizar.",
		OperationID: "setAgentTools",
		Tags:        []string{"Agents"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{agentIDParam},
		RequestBody: &docs.RequestBody{Description: "Lista de IDs de tools", Required: true, Value: docs.GenericArray()},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Tools asignadas", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})
}
