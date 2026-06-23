package server

import (
	"net/http"

	"github.com/getkin/kin-openapi/openapi3"

	"gratia/internal/docs"
	"gratia/internal/handlers"
)

// registerChatRoutes wires chat sessions, messages and attachments.
//
// Historical note: the original server.go registered GET
// /api/v1/chat/sessions/{id} twice (once before and once after the CREATE
// route). chi.Mux.Method replaces handlers silently and both entries used
// handlers.GetChatSession, so the duplication is benign; preserved here to
// keep behaviour identical to the pre-refactor router.
func (s *Server) registerChatRoutes(deps routeDeps) {
	sessionIDParam := docs.PathParam("id", "Identificador de la sesi?n")

	s.registerRoute(http.MethodGet, "/api/v1/chat/sessions", deps.withAuth(http.HandlerFunc(handlers.ListChatSessions)), &docs.Route{
		Summary:     "Listar sesiones de chat",
		Description: "Devuelve las sesiones de chat del usuario autenticado.",
		OperationID: "listChatSessions",
		Tags:        []string{"Chat"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Colecci?n de sesiones", Value: docs.GenericArray()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})

	s.registerRoute(http.MethodGet, "/api/v1/chat/sessions/{id}", deps.withAuth(http.HandlerFunc(handlers.GetChatSession)), &docs.Route{
		Summary:     "Obtener sesi?n",
		Description: "Devuelve el detalle de una sesi?n de chat.",
		OperationID: "getChatSession",
		Tags:        []string{"Chat"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{sessionIDParam},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Detalle de sesi?n", Value: docs.GenericObject()},
			http.StatusNotFound:     {Description: "Sesi?n inexistente", Value: docs.ErrorSchema()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})

	s.registerRoute(http.MethodDelete, "/api/v1/chat/sessions/{id}", deps.withAuth(http.HandlerFunc(handlers.DeleteChatSession)), &docs.Route{
		Summary:     "Eliminar sesi?n",
		Description: "Elimina una sesi?n de chat y sus mensajes.",
		OperationID: "deleteChatSession",
		Tags:        []string{"Chat"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{sessionIDParam},
		Responses: map[int]docs.Response{
			http.StatusNoContent:    {Description: "Sesi?n eliminada"},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})

	s.registerRoute(http.MethodPatch, "/api/v1/chat/sessions/{id}", deps.withAuth(http.HandlerFunc(handlers.PatchChatSession)), &docs.Route{
		Summary:     "Actualizar sesi?n",
		Description: "Modifica el t?tulo de una sesi?n de chat.",
		OperationID: "patchChatSession",
		Tags:        []string{"Chat"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{sessionIDParam},
		Responses: map[int]docs.Response{
			http.StatusNoContent:    {Description: "Sesi?n actualizada"},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})

	s.registerRoute(http.MethodGet, "/api/v1/chat/sessions/{id}/messages", deps.withAuth(http.HandlerFunc(handlers.ListChatMessagesEnhanced)), &docs.Route{
		Summary:     "Listar mensajes (UI)",
		Description: "Devuelve mensajes enriquecidos con tokens, tools, razonamiento y knowledges.",
		OperationID: "listChatMessagesEnhanced",
		Tags:        []string{"Chat"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{sessionIDParam},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Mensajes enriquecidos", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})

	// Endpoint legacy para backward compatibility
	s.registerRoute(http.MethodGet, "/api/v1/chat/sessions/{id}/messages/raw", deps.withAuth(http.HandlerFunc(handlers.ListChatMessages)), nil)

	s.registerRoute(http.MethodPost, "/api/v1/chat/sessions/{id}/attachments", deps.withAuth(http.HandlerFunc(handlers.UploadChatAttachment)), nil)
	s.registerRoute(http.MethodGet, "/api/v1/chat/attachments/{id}", deps.withAuth(http.HandlerFunc(handlers.GetChatAttachment)), nil)
	s.registerRoute(http.MethodPost, "/api/v1/chat/sessions/{id}/run", deps.withAuth(http.HandlerFunc(handlers.RunChatSession)), nil)

	s.registerRoute(http.MethodPost, "/api/v1/chat/sessions/{id}/messages", deps.withAuth(http.HandlerFunc(handlers.PostChatMessage)), &docs.Route{
		Summary:     "Enviar mensaje",
		Description: "A?ade un mensaje del usuario a la sesi?n.",
		OperationID: "postChatMessage",
		Tags:        []string{"Chat"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{sessionIDParam},
		Responses: map[int]docs.Response{
			http.StatusCreated:      {Description: "Mensaje creado", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})

	s.registerRoute(http.MethodPost, "/api/v1/chat/sessions", deps.withAuth(http.HandlerFunc(handlers.CreateChatSession)), &docs.Route{
		Summary:     "Crear sesi?n de chat",
		Description: "Inicia una nueva conversaci?n con un agente.",
		OperationID: "createChatSession",
		Tags:        []string{"Chat"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		RequestBody: &docs.RequestBody{Description: "Agente y t?tulo opcional", Required: true, Value: docs.GenericObject()},
		Responses: map[int]docs.Response{
			http.StatusCreated:      {Description: "Sesi?n creada", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})

	// NOTE: kept on purpose to preserve original (idempotent) double registration.
	s.registerRoute(http.MethodGet, "/api/v1/chat/sessions/{id}", deps.withAuth(http.HandlerFunc(handlers.GetChatSession)), &docs.Route{
		Summary:     "Obtener sesi?n",
		Description: "Devuelve el detalle de una sesi?n de chat.",
		OperationID: "getChatSession",
		Tags:        []string{"Chat"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{sessionIDParam},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Detalle de sesi?n", Value: docs.GenericObject()},
			http.StatusNotFound:     {Description: "Sesi?n inexistente", Value: docs.ErrorSchema()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})
}
