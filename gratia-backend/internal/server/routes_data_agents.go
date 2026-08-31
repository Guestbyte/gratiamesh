package server

import (
	"net/http"

	"github.com/getkin/kin-openapi/openapi3"

	"gratia/internal/docs"
	"gratia/internal/handlers"
)

// registerDataAgentRoutes wires the V1 data agent REST API.
//
//   GET    /api/v1/data-agents
//   POST   /api/v1/data-agents
//   GET    /api/v1/data-agents/{id}
//   PUT    /api/v1/data-agents/{id}
//   DELETE /api/v1/data-agents/{id}
//   POST   /api/v1/data-agents/{id}/ask
//   GET    /api/v1/data-agents/{id}/invocations
//
// CRUD goes through the gratia.data_agents table. The /ask handler
// reads from the in-memory registry (handlers.DataAgentRegistry)
// which is wired at server boot on pods that load data agents.
func (s *Server) registerDataAgentRoutes(deps routeDeps) {
	idParam := docs.PathParam("id", "Identificador del data agent")

	s.registerRoute(http.MethodGet, "/api/v1/data-agents", deps.withPerm("data_agents.read")(http.HandlerFunc(handlers.ListDataAgents)), &docs.Route{
		Summary:     "Listar data agents",
		Description: "Devuelve la lista de data agents (configuraciones de datos consultables).",
		OperationID: "listDataAgents",
		Tags:        []string{"Data Agents"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Colección de data agents", Value: docs.GenericArray()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})

	s.registerRoute(http.MethodPost, "/api/v1/data-agents", deps.withPerm("data_agents.create")(http.HandlerFunc(handlers.CreateDataAgent)), &docs.Route{
		Summary:     "Crear data agent",
		Description: "Crea un nuevo data agent. El indicator se deriva del name si se omite.",
		OperationID: "createDataAgent",
		Tags:        []string{"Data Agents"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		RequestBody: &docs.RequestBody{Description: "Datos del data agent", Required: true, Value: &handlers.DataAgentRequest{}},
		Responses: map[int]docs.Response{
			http.StatusCreated:      {Description: "Data agent creado", Value: docs.GenericObject()},
			http.StatusBadRequest:   {Description: "Body inválido", Value: docs.ErrorSchema()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})

	s.registerRoute(http.MethodGet, "/api/v1/data-agents/{id}", deps.withPerm("data_agents.read")(http.HandlerFunc(handlers.GetDataAgent)), &docs.Route{
		Summary:     "Obtener data agent",
		Description: "Devuelve el detalle de un data agent, incluyendo su schema detectado.",
		OperationID: "getDataAgent",
		Tags:        []string{"Data Agents"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{idParam},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Detalle del data agent", Value: docs.GenericObject()},
			http.StatusNotFound:     {Description: "Data agent inexistente", Value: docs.ErrorSchema()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})

	s.registerRoute(http.MethodPut, "/api/v1/data-agents/{id}", deps.withPerm("data_agents.update")(http.HandlerFunc(handlers.UpdateDataAgent)), &docs.Route{
		Summary:     "Actualizar data agent",
		Description: "Modifica un data agent existente.",
		OperationID: "updateDataAgent",
		Tags:        []string{"Data Agents"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{idParam},
		RequestBody: &docs.RequestBody{Description: "Datos a actualizar", Required: true, Value: &handlers.DataAgentRequest{}},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Data agent actualizado", Value: docs.GenericObject()},
			http.StatusBadRequest:   {Description: "Body inválido", Value: docs.ErrorSchema()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})

	s.registerRoute(http.MethodDelete, "/api/v1/data-agents/{id}", deps.withPerm("data_agents.delete")(http.HandlerFunc(handlers.DeleteDataAgent)), &docs.Route{
		Summary:     "Eliminar data agent",
		Description: "Elimina un data agent y todas sus invocaciones.",
		OperationID: "deleteDataAgent",
		Tags:        []string{"Data Agents"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{idParam},
		Responses: map[int]docs.Response{
			http.StatusNoContent:    {Description: "Data agent eliminado"},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})

	s.registerRoute(http.MethodPost, "/api/v1/data-agents/{id}/ask", deps.withPerm("data_agents.invoke")(http.HandlerFunc(handlers.AskDataAgent)), &docs.Route{
		Summary:     "Preguntar al data agent",
		Description: "Envía una pregunta en lenguaje natural y recibe filas + SQL generado. Solo en pods con el registry cargado.",
		OperationID: "askDataAgent",
		Tags:        []string{"Data Agents"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{idParam},
		RequestBody: &docs.RequestBody{Description: "Pregunta", Required: true, Value: &handlers.AskDataAgentRequest{}},
		Responses: map[int]docs.Response{
			http.StatusOK:              {Description: "Respuesta con SQL + filas", Value: docs.GenericObject()},
			http.StatusNotFound:        {Description: "Data agent no cargado en este pod", Value: docs.ErrorSchema()},
			http.StatusServiceUnavailable: {Description: "Registry no disponible en este pod", Value: docs.ErrorSchema()},
			http.StatusUnauthorized:    docs.AuthRequired(),
		},
	})

	s.registerRoute(http.MethodGet, "/api/v1/data-agents/{id}/invocations", deps.withPerm("data_agents.read")(http.HandlerFunc(handlers.ListDataAgentInvocations)), &docs.Route{
		Summary:     "Listar invocaciones",
		Description: "Devuelve las últimas invocaciones de un data agent (audit + métricas).",
		OperationID: "listDataAgentInvocations",
		Tags:        []string{"Data Agents"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{idParam},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Colección de invocaciones", Value: docs.GenericArray()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})
}
