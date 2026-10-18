package server

import (
	"net/http"

	"github.com/getkin/kin-openapi/openapi3"

	"gratia/internal/docs"
	"gratia/internal/handlers"
)

// registerToolRoutes wires the standalone tool CRUD and MCP server CRUD.
// Agent-to-tool assignment (PUT /agents/{id}/tools) belongs to the Agents
// domain and lives in routes_agents.go.
func (s *Server) registerToolRoutes(deps routeDeps) {
	toolIDParam := docs.PathParam("id", "Identificador del tool")
	s.registerRoute(http.MethodGet, "/api/v1/tools", deps.withPerm("tools.read")(http.HandlerFunc(handlers.ListTools)), &docs.Route{
		Summary:     "Listar tools",
		Description: "Devuelve la lista de herramientas disponibles para los agentes.",
		OperationID: "listTools",
		Tags:        []string{"Tools"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Colecci?n de tools", Value: docs.GenericArray()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})
	s.registerRoute(http.MethodPost, "/api/v1/tools", deps.withPerm("tools.create")(http.HandlerFunc(handlers.CreateTool)), &docs.Route{
		Summary:     "Crear tool",
		Description: "Registra una nueva herramienta (ej. funci?n, API externa).",
		OperationID: "createTool",
		Tags:        []string{"Tools"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		RequestBody: &docs.RequestBody{Description: "Definici?n de la tool", Required: true, Value: docs.GenericObject()},
		Responses: map[int]docs.Response{
			http.StatusCreated:      {Description: "Tool creada", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})
	// Static path before /tools/{id} so "http-endpoints" is not captured as an id.
	s.registerRoute(http.MethodGet, "/api/v1/tools/http-endpoints", deps.withPerm("tools.read")(http.HandlerFunc(handlers.ListToolHTTPSummaries)), &docs.Route{
		Summary:     "Resumen de endpoints HTTP de tools",
		OperationID: "listToolHTTPSummaries",
		Tags:        []string{"Tools"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Lista id/tool_id/enabled", Value: docs.GenericArray()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})
	s.registerRoute(http.MethodGet, "/api/v1/tools/{id}", deps.withPerm("tools.read")(http.HandlerFunc(handlers.GetTool)), &docs.Route{
		Summary:     "Obtener tool",
		Description: "Devuelve el detalle de una herramienta.",
		OperationID: "getTool",
		Tags:        []string{"Tools"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{toolIDParam},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Detalle de la tool", Value: docs.GenericObject()},
			http.StatusNotFound:     {Description: "Tool inexistente", Value: docs.ErrorSchema()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})
	s.registerRoute(http.MethodPut, "/api/v1/tools/{id}", deps.withPerm("tools.update")(http.HandlerFunc(handlers.UpdateTool)), &docs.Route{
		Summary:     "Actualizar tool",
		Description: "Modifica la configuraci?n de una herramienta existente.",
		OperationID: "updateTool",
		Tags:        []string{"Tools"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{toolIDParam},
		RequestBody: &docs.RequestBody{Description: "Datos a actualizar", Required: true, Value: docs.GenericObject()},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Tool actualizada", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})
	s.registerRoute(http.MethodDelete, "/api/v1/tools/{id}", deps.withPerm("tools.delete")(http.HandlerFunc(handlers.DeleteTool)), &docs.Route{
		Summary:     "Eliminar tool",
		Description: "Elimina una herramienta.",
		OperationID: "deleteTool",
		Tags:        []string{"Tools"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{toolIDParam},
		Responses: map[int]docs.Response{
			http.StatusNoContent:    {Description: "Tool eliminada"},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})

	s.registerRoute(http.MethodGet, "/api/v1/tools/{id}/http", deps.withPerm("tools.http_expose")(http.HandlerFunc(handlers.GetToolHTTP)), &docs.Route{
		Summary:     "Estado HTTP externo de una tool",
		OperationID: "getToolHTTP",
		Tags:        []string{"Tools"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{toolIDParam},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Endpoint HTTP", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})
	s.registerRoute(http.MethodPut, "/api/v1/tools/{id}/http", deps.withPerm("tools.http_expose")(http.HandlerFunc(handlers.PutToolHTTP)), &docs.Route{
		Summary:     "Habilitar/configurar acceso HTTP externo",
		OperationID: "putToolHTTP",
		Tags:        []string{"Tools"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{toolIDParam},
		RequestBody: &docs.RequestBody{Description: "enabled + knobs", Required: true, Value: docs.GenericObject()},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Endpoint actualizado", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})
	s.registerRoute(http.MethodGet, "/api/v1/tools/{id}/http/invocations", deps.withPerm("tools.http_expose")(http.HandlerFunc(handlers.ListToolHTTPInvocations)), &docs.Route{
		Summary:     "Últimas invocaciones HTTP de una tool",
		OperationID: "listToolHTTPInvocations",
		Tags:        []string{"Tools"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{toolIDParam},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Invocaciones", Value: docs.GenericArray()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})
	s.registerRoute(http.MethodGet, "/api/v1/tools/{id}/http/keys", deps.withPerm("tools.http_expose")(http.HandlerFunc(handlers.ListToolHTTPKeys)), &docs.Route{
		Summary:     "Listar keys tk_* del Function URL",
		OperationID: "listToolHTTPKeys",
		Tags:        []string{"Tools"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{toolIDParam},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Keys (sin secreto)", Value: docs.GenericArray()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})
	s.registerRoute(http.MethodPost, "/api/v1/tools/{id}/http/keys", deps.withPerm("tools.http_expose")(http.HandlerFunc(handlers.CreateToolHTTPKey)), &docs.Route{
		Summary:     "Crear key tk_* (plaintext una vez)",
		OperationID: "createToolHTTPKey",
		Tags:        []string{"Tools"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{toolIDParam},
		RequestBody: &docs.RequestBody{Description: "name + expires_at opcional", Required: true, Value: docs.GenericObject()},
		Responses: map[int]docs.Response{
			http.StatusCreated:      {Description: "Key creada + api_key plaintext", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})
	keyIDParam := docs.PathParam("keyId", "UUID de tool_http_keys")
	s.registerRoute(http.MethodDelete, "/api/v1/tools/{id}/http/keys/{keyId}", deps.withPerm("tools.http_expose")(http.HandlerFunc(handlers.RevokeToolHTTPKey)), &docs.Route{
		Summary:     "Revocar key tk_*",
		OperationID: "revokeToolHTTPKey",
		Tags:        []string{"Tools"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{toolIDParam, keyIDParam},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Key revocada", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})
	s.registerRoute(http.MethodPost, "/api/v1/tools/{id}/invoke", deps.withPerm("tools.invoke")(http.HandlerFunc(handlers.ToolInvoke)), &docs.Route{
		Summary:     "Probar invocación sync de una tool MCP",
		Description: "Admin Try: mismo tools.Invoke que Function URL; auth JWT/sesión (no solo sl_*).",
		OperationID: "invokeTool",
		Tags:        []string{"Tools"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{toolIDParam},
		RequestBody: &docs.RequestBody{Description: "Args JSON object", Required: false, Value: docs.GenericObject()},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Resultado", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})

	groupIDParam := docs.PathParam("id", "Identificador del tool group")
	s.registerRoute(http.MethodGet, "/api/v1/tool-groups", deps.withPerm("tools.read")(http.HandlerFunc(handlers.ListToolGroups)), &docs.Route{
		Summary:     "Listar tool groups",
		Description: "Carpetas/toolbox de tools (sistema + custom).",
		OperationID: "listToolGroups",
		Tags:        []string{"Tools"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Colección de groups", Value: docs.GenericArray()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})
	s.registerRoute(http.MethodPost, "/api/v1/tool-groups", deps.withPerm("tools.create")(http.HandlerFunc(handlers.CreateToolGroup)), &docs.Route{
		Summary:     "Crear tool group",
		Description: "Crea un grupo custom de tools.",
		OperationID: "createToolGroup",
		Tags:        []string{"Tools"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		RequestBody: &docs.RequestBody{Description: "name/slug/description", Required: true, Value: docs.GenericObject()},
		Responses: map[int]docs.Response{
			http.StatusCreated:      {Description: "Group creado", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})
	s.registerRoute(http.MethodGet, "/api/v1/tool-groups/{id}", deps.withPerm("tools.read")(http.HandlerFunc(handlers.GetToolGroup)), &docs.Route{
		Summary:     "Obtener tool group",
		OperationID: "getToolGroup",
		Tags:        []string{"Tools"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{groupIDParam},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Detalle", Value: docs.GenericObject()},
			http.StatusNotFound:     {Description: "No encontrado", Value: docs.ErrorSchema()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})
	s.registerRoute(http.MethodPut, "/api/v1/tool-groups/{id}", deps.withPerm("tools.update")(http.HandlerFunc(handlers.UpdateToolGroup)), &docs.Route{
		Summary:     "Actualizar tool group",
		OperationID: "updateToolGroup",
		Tags:        []string{"Tools"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{groupIDParam},
		RequestBody: &docs.RequestBody{Description: "name/description", Required: true, Value: docs.GenericObject()},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Group actualizado", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})
	s.registerRoute(http.MethodDelete, "/api/v1/tool-groups/{id}", deps.withPerm("tools.delete")(http.HandlerFunc(handlers.DeleteToolGroup)), &docs.Route{
		Summary:     "Eliminar tool group",
		Description: "Elimina un group custom; mueve tools a ungrouped.",
		OperationID: "deleteToolGroup",
		Tags:        []string{"Tools"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{groupIDParam},
		Responses: map[int]docs.Response{
			http.StatusNoContent:    {Description: "Group eliminado"},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})

	mcpIDParam := docs.PathParam("id", "Identificador del servidor MCP")
	s.registerRoute(http.MethodGet, "/api/v1/mcp/servers", deps.withPerm("tools.read")(http.HandlerFunc(handlers.ListMCPServers)), &docs.Route{
		Summary:     "Listar servidores MCP",
		Description: "Devuelve la lista de servidores Model Context Protocol configurados.",
		OperationID: "listMCPServers",
		Tags:        []string{"MCP"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Colecci?n de servidores MCP", Value: docs.GenericArray()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})
	s.registerRoute(http.MethodPost, "/api/v1/mcp/servers", deps.withPerm("tools.create")(http.HandlerFunc(handlers.CreateMCPServer)), &docs.Route{
		Summary:     "Crear servidor MCP",
		Description: "Registra un nuevo servidor MCP para extender capacidades de los agentes.",
		OperationID: "createMCPServer",
		Tags:        []string{"MCP"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		RequestBody: &docs.RequestBody{Description: "Configuraci?n del servidor MCP", Required: true, Value: &handlers.MCPServerRequest{}},
		Responses: map[int]docs.Response{
			http.StatusCreated:      {Description: "Servidor MCP creado", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})
	s.registerRoute(http.MethodGet, "/api/v1/mcp/servers/{id}", deps.withPerm("tools.read")(http.HandlerFunc(handlers.GetMCPServer)), &docs.Route{
		Summary:     "Obtener servidor MCP",
		Description: "Devuelve el detalle de un servidor MCP.",
		OperationID: "getMCPServer",
		Tags:        []string{"MCP"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{mcpIDParam},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Detalle del servidor MCP", Value: docs.GenericObject()},
			http.StatusNotFound:     {Description: "Servidor MCP inexistente", Value: docs.ErrorSchema()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})
	s.registerRoute(http.MethodPut, "/api/v1/mcp/servers/{id}", deps.withPerm("tools.update")(http.HandlerFunc(handlers.UpdateMCPServer)), &docs.Route{
		Summary:     "Actualizar servidor MCP",
		Description: "Modifica la configuraci?n de un servidor MCP existente.",
		OperationID: "updateMCPServer",
		Tags:        []string{"MCP"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{mcpIDParam},
		RequestBody: &docs.RequestBody{Description: "Datos a actualizar", Required: true, Value: &handlers.MCPServerRequest{}},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Servidor MCP actualizado", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})
	s.registerRoute(http.MethodDelete, "/api/v1/mcp/servers/{id}", deps.withPerm("tools.delete")(http.HandlerFunc(handlers.DeleteMCPServer)), &docs.Route{
		Summary:     "Eliminar servidor MCP",
		Description: "Elimina un servidor MCP.",
		OperationID: "deleteMCPServer",
		Tags:        []string{"MCP"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{mcpIDParam},
		Responses: map[int]docs.Response{
			http.StatusNoContent:    {Description: "Servidor MCP eliminado"},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})
}
