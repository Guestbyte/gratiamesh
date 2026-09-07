package server

import (
	"net/http"

	"github.com/getkin/kin-openapi/openapi3"

	"gratia/internal/docs"
	"gratia/internal/handlers"
)

// registerToolHTTPRoutes wires the public Function URL (sl_* only).
func (s *Server) registerToolHTTPRoutes(deps routeDeps) {
	idParam := docs.PathParam("id", "UUID del tool_http_endpoint")
	s.registerRoute(http.MethodPost, "/api/v1/t/{id}", deps.withAPIKeyOnly(http.HandlerFunc(handlers.ToolHTTPInvoke)), &docs.Route{
		Summary:     "Invocar tool vía HTTP (Function URL)",
		Description: "Ejecuta una tool MCP opted-in de forma síncrona. Auth: Bearer sl_* únicamente (no JWT). Header opcional Idempotency-Key (o X-Gratia-Idempotency-Key): reintentos con la misma clave y el mismo body reutilizan la respuesta cacheada 24h; misma clave con body distinto → 409.",
		OperationID: "toolHTTPInvoke",
		Tags:        []string{"Tools"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters: openapi3.Parameters{
			idParam,
			docs.HeaderParam("Idempotency-Key", "Clave opcional generada por el cliente; evita re-ejecutar MCP en retries"),
		},
		RequestBody: &docs.RequestBody{Description: "Args JSON de la tool", Required: false, Value: docs.GenericObject()},
		Responses: map[int]docs.Response{
			http.StatusOK:                  {Description: "Resultado", Value: docs.GenericObject()},
			http.StatusUnauthorized:        docs.AuthRequired(),
			http.StatusNotFound:            {Description: "Endpoint no encontrado o disabled", Value: docs.ErrorSchema()},
			http.StatusConflict:            {Description: "Idempotency-Key reutilizada con body distinto", Value: docs.ErrorSchema()},
			http.StatusGatewayTimeout:      {Description: "Timeout", Value: docs.ErrorSchema()},
			http.StatusBadGateway:          {Description: "Error MCP", Value: docs.ErrorSchema()},
			http.StatusTooManyRequests:     {Description: "Rate limit", Value: docs.ErrorSchema()},
			http.StatusUnprocessableEntity: {Description: "Args inválidos", Value: docs.ErrorSchema()},
		},
	})
}
