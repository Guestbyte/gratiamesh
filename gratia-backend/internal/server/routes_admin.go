package server

import (
	"net/http"

	"github.com/getkin/kin-openapi/openapi3"

	"gratia/internal/docs"
	"gratia/internal/handlers"
)

// registerAdminRoutes wires the Dead Letter Queue inspection and retry
// endpoints. These are admin-only and intentionally separate from the
// rest of /api/v1 so an authorisation policy can be applied at the
// /api/v1/admin prefix.
func (s *Server) registerAdminRoutes(deps routeDeps) {
	dlqIDParam := docs.PathParam("id", "Identificador del job fallido")
	s.registerRoute(http.MethodGet, "/api/v1/admin/dlq", deps.withAuth(http.HandlerFunc(handlers.ListDLQ)), &docs.Route{
		Summary:     "Listar DLQ",
		Description: "Devuelve los jobs fallidos (Dead Letter Queue).",
		OperationID: "listDLQ",
		Tags:        []string{"Admin"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Colecci?n de jobs fallidos", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})

	s.registerRoute(http.MethodGet, "/api/v1/admin/dlq/{id}", deps.withAuth(http.HandlerFunc(handlers.GetDLQItem)), &docs.Route{
		Summary:     "Obtener job fallido",
		Description: "Devuelve el detalle de un job en DLQ.",
		OperationID: "getDLQItem",
		Tags:        []string{"Admin"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{dlqIDParam},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Detalle del job", Value: docs.GenericObject()},
			http.StatusNotFound:     {Description: "Job no encontrado", Value: docs.ErrorSchema()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})

	s.registerRoute(http.MethodPost, "/api/v1/admin/dlq/{id}/retry", deps.withAuth(http.HandlerFunc(handlers.RetryDLQItem)), &docs.Route{
		Summary:     "Reintentar job",
		Description: "Marca un job fallido para reintento.",
		OperationID: "retryDLQItem",
		Tags:        []string{"Admin"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{dlqIDParam},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Job marcado para reintento", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})

	s.registerRoute(http.MethodDelete, "/api/v1/admin/dlq/{id}", deps.withAuth(http.HandlerFunc(handlers.DeleteDLQItem)), &docs.Route{
		Summary:     "Eliminar job fallido",
		Description: "Elimina un job de la DLQ.",
		OperationID: "deleteDLQItem",
		Tags:        []string{"Admin"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{dlqIDParam},
		Responses: map[int]docs.Response{
			http.StatusNoContent:    {Description: "Job eliminado"},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})
}
