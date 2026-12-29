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

	s.registerRoute(http.MethodGet, "/api/v1/sandboxes/runtime", deps.withPerm("sandboxes.read")(http.HandlerFunc(handlers.GetSandboxesRuntime)), &docs.Route{
		Summary:     "Sandbox deployment runtime (UI controls)",
		Description: "Returns operator mode and which sandbox admin fields are editable for this environment.",
		Tags:        []string{"sandboxes"},
		Responses: map[int]docs.Response{
			http.StatusOK: {Description: "Runtime contract", Value: docs.GenericObject()},
		},
	})

	s.registerRoute(http.MethodGet, "/api/v1/sandboxes", deps.withPerm("sandboxes.read")(http.HandlerFunc(handlers.ListSandboxes)), &docs.Route{
		Summary:     "Listar sandboxes",
		OperationID: "listSandboxes",
		Tags:        []string{"Sandboxes"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Colección de sandboxes", Value: docs.GenericArray()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})
	s.registerRoute(http.MethodGet, "/api/v1/sandboxes/runtime-stats", deps.withPerm("sandboxes.read")(http.HandlerFunc(handlers.ListSandboxesRuntimeStats)), &docs.Route{
		Summary:     "CPU/RAM en vivo de pods MCP por sandbox",
		OperationID: "listSandboxesRuntimeStats",
		Tags:        []string{"Sandboxes"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{
			http.StatusOK:             {Description: "Métricas por sandbox", Value: docs.GenericArray()},
			http.StatusNotImplemented: {Description: "Operator deshabilitado", Value: docs.ErrorSchema()},
			http.StatusUnauthorized:   docs.AuthRequired(),
		},
	})
	s.registerRoute(http.MethodPost, "/api/v1/sandboxes", deps.withPerm("sandboxes.create")(http.HandlerFunc(handlers.CreateSandbox)), &docs.Route{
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
	s.registerRoute(http.MethodGet, "/api/v1/sandboxes/{id}", deps.withPerm("sandboxes.read")(http.HandlerFunc(handlers.GetSandbox)), &docs.Route{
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
	s.registerRoute(http.MethodPut, "/api/v1/sandboxes/{id}", deps.withPerm("sandboxes.update")(http.HandlerFunc(handlers.UpdateSandbox)), &docs.Route{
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
	s.registerRoute(http.MethodDelete, "/api/v1/sandboxes/{id}", deps.withPerm("sandboxes.delete")(http.HandlerFunc(handlers.DeleteSandbox)), &docs.Route{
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
	s.registerRoute(http.MethodPost, "/api/v1/sandboxes/probe-url", deps.withPerm("sandboxes.create")(http.HandlerFunc(handlers.ProbeSandboxURL)), &docs.Route{
		Summary:     "Probe una URL MCP remota (sin persistir)",
		Description: "Handshake MCP initialize contra la URL; usado por el formulario New sandbox (remote URL).",
		OperationID: "probeSandboxURL",
		Tags:        []string{"Sandboxes"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		RequestBody: &docs.RequestBody{Required: true, Value: docs.GenericObject()},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Resultado del probe (reachable/unreachable)", Value: docs.GenericObject()},
			http.StatusBadRequest:   {Description: "URL ausente o inválida", Value: docs.ErrorSchema()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})
	s.registerRoute(http.MethodPost, "/api/v1/sandboxes/{id}/probe", deps.withPerm("sandboxes.update")(http.HandlerFunc(handlers.ProbeSandbox)), &docs.Route{
		Summary:     "Probe del sandbox remoto y persistencia del estado",
		Description: "Comprueba internal_base_url (handshake MCP) y guarda el resultado en config.probe.",
		OperationID: "probeSandbox",
		Tags:        []string{"Sandboxes"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{sandboxIDParam},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Resultado del probe + sandbox actualizado", Value: docs.GenericObject()},
			http.StatusBadRequest:   {Description: "Sandbox sin URL remota", Value: docs.ErrorSchema()},
			http.StatusNotFound:     {Description: "Sandbox inexistente", Value: docs.ErrorSchema()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})
	s.registerRoute(http.MethodPost, "/api/v1/sandbox-runtime/invoke", handlers.SandboxRuntimeKeyMiddleware(http.HandlerFunc(handlers.SandboxRuntimeInvoke)), &docs.Route{
		Summary:     "Sandbox runtime helper invoke",
		Description: "call_agent|call_tool|call_model for operated sandboxes (Bearer sb_*).",
		OperationID: "sandboxRuntimeInvoke",
		Tags:        []string{"Sandboxes"},
		RequestBody: &docs.RequestBody{Required: true, Value: docs.GenericObject()},
		Responses: map[int]docs.Response{
			http.StatusOK:        {Description: "Helper result", Value: docs.GenericObject()},
			http.StatusAccepted:  {Description: "Background job enqueued", Value: docs.GenericObject()},
			http.StatusForbidden: {Description: "Allowlist or depth", Value: docs.ErrorSchema()},
		},
	})
	s.registerRoute(http.MethodGet, "/api/v1/sandbox-runtime/jobs/{id}", handlers.SandboxRuntimeKeyMiddleware(http.HandlerFunc(handlers.SandboxRuntimeJobStatus)), &docs.Route{
		Summary:     "Sandbox runtime helper job status",
		OperationID: "sandboxRuntimeJobStatus",
		Tags:        []string{"Sandboxes"},
		Parameters:  openapi3.Parameters{docs.PathParam("id", "Background job id")},
		Responses: map[int]docs.Response{
			http.StatusOK: {Description: "Job status", Value: docs.GenericObject()},
		},
	})
	s.registerRoute(http.MethodGet, "/api/v1/sandboxes/{id}/runtime", deps.withPerm("sandboxes.read")(http.HandlerFunc(handlers.GetSandboxRuntimeAllowlist)), &docs.Route{
		Summary:     "Get sandbox runtime allowlist",
		OperationID: "getSandboxRuntimeAllowlist",
		Tags:        []string{"Sandboxes"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{sandboxIDParam},
		Responses: map[int]docs.Response{
			http.StatusOK: {Description: "Allowlist + key status", Value: docs.GenericObject()},
		},
	})
	s.registerRoute(http.MethodPut, "/api/v1/sandboxes/{id}/runtime", deps.withPerm("sandboxes.update")(http.HandlerFunc(handlers.PutSandboxRuntimeAllowlist)), &docs.Route{
		Summary:     "Set sandbox runtime allowlist",
		OperationID: "putSandboxRuntimeAllowlist",
		Tags:        []string{"Sandboxes"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{sandboxIDParam},
		RequestBody: &docs.RequestBody{Required: true, Value: docs.GenericObject()},
		Responses: map[int]docs.Response{
			http.StatusOK: {Description: "Sandbox updated", Value: docs.GenericObject()},
		},
	})
	s.registerRoute(http.MethodPost, "/api/v1/sandboxes/{id}/runtime/test", deps.withPerm("sandboxes.invoke")(http.HandlerFunc(handlers.TestSandboxRuntime)), &docs.Route{
		Summary:     "Test sandbox runtime helper (admin)",
		OperationID: "testSandboxRuntime",
		Tags:        []string{"Sandboxes"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{sandboxIDParam},
		RequestBody: &docs.RequestBody{Required: true, Value: docs.GenericObject()},
		Responses: map[int]docs.Response{
			http.StatusOK: {Description: "Helper result", Value: docs.GenericObject()},
		},
	})
	s.registerRoute(http.MethodPost, "/api/v1/sandboxes/{id}/publish", deps.withPerm("sandboxes.publish")(http.HandlerFunc(handlers.PublishSandbox)), &docs.Route{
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
	s.registerRoute(http.MethodGet, "/api/v1/sandboxes/{id}/commands", deps.withPerm("sandboxes.read")(http.HandlerFunc(handlers.ListSandboxCommands)), &docs.Route{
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
	s.registerRoute(http.MethodPost, "/api/v1/sandboxes/{id}/commands", deps.withPerm("sandboxes.commands")(http.HandlerFunc(handlers.CreateSandboxCommand)), &docs.Route{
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
	s.registerRoute(http.MethodPost, "/api/v1/sandboxes/{id}/commands/validate", deps.withPerm("sandboxes.commands")(http.HandlerFunc(handlers.ValidateSandboxCommand)), &docs.Route{
		Summary:     "Validar código de comando (dry-run script_policy)",
		OperationID: "validateSandboxCommand",
		Tags:        []string{"Sandboxes"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{sandboxIDParam},
		RequestBody: &docs.RequestBody{Required: true, Value: docs.GenericObject()},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Código válido", Value: docs.GenericObject()},
			http.StatusBadRequest:   {Description: "Política o contrato fallido", Value: docs.ErrorSchema()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})
	s.registerRoute(http.MethodPut, "/api/v1/sandboxes/{id}/commands/{commandId}", deps.withPerm("sandboxes.commands")(http.HandlerFunc(handlers.UpdateSandboxCommand)), &docs.Route{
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
	s.registerRoute(http.MethodDelete, "/api/v1/sandboxes/{id}/commands/{commandId}", deps.withPerm("sandboxes.commands")(http.HandlerFunc(handlers.DeleteSandboxCommand)), &docs.Route{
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
	s.registerRoute(http.MethodPost, "/api/v1/sandboxes/{id}/deploy", deps.withPerm("sandboxes.deploy")(http.HandlerFunc(handlers.DeploySandbox)), &docs.Route{
		Summary:     "Desplegar sandbox MCP en K8s",
		OperationID: "deploySandbox",
		Tags:        []string{"Sandboxes"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{sandboxIDParam},
		Responses: map[int]docs.Response{
			http.StatusOK:             {Description: "Sandbox desplegado", Value: docs.GenericObject()},
			http.StatusNotImplemented: {Description: "Operator deshabilitado", Value: docs.ErrorSchema()},
			http.StatusUnauthorized:   docs.AuthRequired(),
		},
	})
	s.registerRoute(http.MethodPost, "/api/v1/sandboxes/{id}/stop", deps.withPerm("sandboxes.runtime")(http.HandlerFunc(handlers.StopSandbox)), &docs.Route{
		Summary:     "Detener sandbox MCP (scale 0)",
		OperationID: "stopSandbox",
		Tags:        []string{"Sandboxes"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{sandboxIDParam},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Sandbox detenido", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})
	s.registerRoute(http.MethodPost, "/api/v1/sandboxes/{id}/restart", deps.withPerm("sandboxes.runtime")(http.HandlerFunc(handlers.RestartSandbox)), &docs.Route{
		Summary:     "Reiniciar pods del sandbox MCP",
		OperationID: "restartSandbox",
		Tags:        []string{"Sandboxes"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{sandboxIDParam},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Sandbox reiniciado", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})
	s.registerRoute(http.MethodGet, "/api/v1/sandboxes/{id}/logs", deps.withPerm("sandboxes.logs")(http.HandlerFunc(handlers.SandboxLogs)), &docs.Route{
		Summary:     "Logs del pod MCP del sandbox",
		OperationID: "sandboxLogs",
		Tags:        []string{"Sandboxes"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{sandboxIDParam},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Últimas líneas de log", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})
	s.registerRoute(http.MethodPost, "/api/v1/sandboxes/{id}/commands/{commandId}/test", deps.withPerm("sandboxes.invoke")(http.HandlerFunc(handlers.TestSandboxCommand)), &docs.Route{
		Summary:     "Probar comando MCP directamente",
		OperationID: "testSandboxCommand",
		Tags:        []string{"Sandboxes"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{sandboxIDParam, commandIDParam},
		RequestBody: &docs.RequestBody{Required: false, Value: docs.GenericObject()},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Resultado del tool call", Value: docs.GenericObject()},
			http.StatusBadGateway:   {Description: "Error MCP", Value: docs.ErrorSchema()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})
	s.registerRoute(http.MethodGet, "/api/v1/tool-invocations", deps.withPerm("tools.read")(http.HandlerFunc(handlers.ListToolInvocations)), &docs.Route{
		Summary:     "Listar invocaciones de tools (auditoría)",
		OperationID: "listToolInvocations",
		Tags:        []string{"Tools"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Invocaciones recientes", Value: docs.GenericArray()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})

	// Admin Agent Linux Workspace Sandboxes (Phase 1 MVP)
	s.registerRoute(http.MethodGet, "/api/v1/admin/agent-sandboxes", deps.withPerm("sandboxes.read")(http.HandlerFunc(handlers.AdminListAgentSandboxes)), &docs.Route{
		Summary: "List agent Linux sandbox sessions and global policy", Tags: []string{"Sandboxes"},
		Security: []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{http.StatusOK: {Description: "Sessions and settings", Value: docs.GenericObject()}},
	})
	s.registerRoute(http.MethodPut, "/api/v1/admin/agent-sandboxes/settings", deps.withPerm("sandboxes.agent_enable")(http.HandlerFunc(handlers.AdminUpdateAgentSandboxSettings)), &docs.Route{
		Summary: "Update global agent sandbox policy and emergency stop", Tags: []string{"Sandboxes"},
		Security: []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{http.StatusOK: {Description: "Updated policy", Value: docs.GenericObject()}},
	})
	s.registerRoute(http.MethodDelete, "/api/v1/admin/agent-sandboxes/snapshots/{id}", deps.withPerm("sandboxes.deploy")(http.HandlerFunc(handlers.AdminDeleteAgentSandboxSnapshot)), &docs.Route{
		Summary: "Delete a persistent agent sandbox workspace snapshot", Tags: []string{"Sandboxes"},
		Security: []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{http.StatusOK: {Description: "Deleted", Value: docs.GenericObject()}},
	})
	s.registerRoute(http.MethodDelete, "/api/v1/admin/agent-sandboxes/{id}", deps.withPerm("sandboxes.deploy")(http.HandlerFunc(handlers.AdminCloseAgentSandbox)), &docs.Route{
		Summary: "Force-close an active agent sandbox session", Tags: []string{"Sandboxes"},
		Security: []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{http.StatusOK: {Description: "Closed", Value: docs.GenericObject()}},
	})
	s.registerRoute(http.MethodGet, "/api/v1/admin/agent-routines", deps.withPerm("sandboxes.read")(http.HandlerFunc(handlers.AdminListAgentRoutines)), &docs.Route{
		Summary: "List scheduled agent routines", Tags: []string{"Sandboxes"},
		Security: []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{http.StatusOK: {Description: "Routines", Value: docs.GenericObject()}},
	})
	s.registerRoute(http.MethodPost, "/api/v1/admin/agent-routines", deps.withPerm("agents.write")(http.HandlerFunc(handlers.AdminCreateAgentRoutine)), &docs.Route{
		Summary: "Create a scheduled agent routine", Tags: []string{"Sandboxes"},
		Security: []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{http.StatusCreated: {Description: "Created", Value: docs.GenericObject()}},
	})
	s.registerRoute(http.MethodPut, "/api/v1/admin/agent-routines/{id}", deps.withPerm("agents.write")(http.HandlerFunc(handlers.AdminUpdateAgentRoutine)), &docs.Route{
		Summary: "Update a scheduled agent routine", Tags: []string{"Sandboxes"},
		Security: []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{http.StatusOK: {Description: "Updated", Value: docs.GenericObject()}},
	})
	s.registerRoute(http.MethodDelete, "/api/v1/admin/agent-routines/{id}", deps.withPerm("agents.write")(http.HandlerFunc(handlers.AdminDeleteAgentRoutine)), &docs.Route{
		Summary: "Delete a scheduled agent routine", Tags: []string{"Sandboxes"},
		Security: []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{http.StatusOK: {Description: "Deleted", Value: docs.GenericObject()}},
	})
	s.registerRoute(http.MethodPost, "/api/v1/admin/agent-routines/{id}/run-now", deps.withPerm("agents.write")(http.HandlerFunc(handlers.AdminRunAgentRoutineNow)), &docs.Route{
		Summary: "Trigger a scheduled agent routine immediately", Tags: []string{"Sandboxes"},
		Security: []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{http.StatusAccepted: {Description: "Enqueued", Value: docs.GenericObject()}},
	})
}
