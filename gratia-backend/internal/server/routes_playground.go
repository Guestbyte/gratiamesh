package server

import (
	"net/http"

	"github.com/getkin/kin-openapi/openapi3"

	"gratia/internal/docs"
	"gratia/internal/handlers"
)

// registerPlaygroundRoutes wires PlayGround sessions, messages and attachments.
//
// Historical note: the original server.go registered GET
// /api/v1/chat/sessions/{id} twice. That path is now /api/v1/playground/sessions/{id}.
func (s *Server) registerPlaygroundRoutes(deps routeDeps) {
	sessionIDParam := docs.PathParam("id", "Session identifier")

	s.registerRoute(http.MethodGet, "/api/v1/playground/sessions", deps.withAuth(http.HandlerFunc(handlers.ListChatSessions)), &docs.Route{
		Summary:     "List PlayGround sessions",
		Description: "Returns PlayGround sessions for the authenticated user.",
		OperationID: "listPlaygroundSessions",
		Tags:        []string{"PlayGround"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Session collection", Value: docs.GenericArray()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})

	s.registerRoute(http.MethodGet, "/api/v1/playground/sessions/{id}", deps.withAuth(http.HandlerFunc(handlers.GetChatSession)), &docs.Route{
		Summary:     "Get session",
		Description: "Returns a PlayGround session.",
		OperationID: "getPlaygroundSession",
		Tags:        []string{"PlayGround"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{sessionIDParam},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Session detail", Value: docs.GenericObject()},
			http.StatusNotFound:     {Description: "Not found", Value: docs.ErrorSchema()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})

	s.registerRoute(http.MethodDelete, "/api/v1/playground/sessions/{id}", deps.withAuth(http.HandlerFunc(handlers.DeleteChatSession)), &docs.Route{
		Summary:     "Delete session",
		Description: "Deletes a PlayGround session and its messages.",
		OperationID: "deletePlaygroundSession",
		Tags:        []string{"PlayGround"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{sessionIDParam},
		Responses: map[int]docs.Response{
			http.StatusNoContent:    {Description: "Deleted"},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})

	s.registerRoute(http.MethodPatch, "/api/v1/playground/sessions/{id}", deps.withAuth(http.HandlerFunc(handlers.PatchChatSession)), &docs.Route{
		Summary:     "Update session",
		Description: "Updates a PlayGround session title.",
		OperationID: "patchPlaygroundSession",
		Tags:        []string{"PlayGround"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{sessionIDParam},
		Responses: map[int]docs.Response{
			http.StatusNoContent:    {Description: "Updated"},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})

	s.registerRoute(http.MethodGet, "/api/v1/playground/sessions/{id}/messages", deps.withAuth(http.HandlerFunc(handlers.ListChatMessagesEnhanced)), &docs.Route{
		Summary:     "List messages (UI)",
		Description: "Returns enriched messages with tokens, tools, reasoning and knowledge refs.",
		OperationID: "listPlaygroundMessagesEnhanced",
		Tags:        []string{"PlayGround"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{sessionIDParam},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Messages", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})

	s.registerRoute(http.MethodGet, "/api/v1/playground/sessions/{id}/messages/raw", deps.withAuth(http.HandlerFunc(handlers.ListChatMessages)), nil)

	s.registerRoute(http.MethodPost, "/api/v1/playground/sessions/{id}/attachments", deps.withAuth(http.HandlerFunc(handlers.UploadChatAttachment)), nil)
	s.registerRoute(http.MethodGet, "/api/v1/playground/attachments/{id}", deps.withAuth(http.HandlerFunc(handlers.GetChatAttachment)), nil)
	s.registerRoute(http.MethodPost, "/api/v1/playground/sessions/{id}/compact", deps.withAuth(http.HandlerFunc(handlers.CompactPlaygroundSession)), &docs.Route{
		Summary:     "Compact session context",
		Description: "Appends an extractive summary for older turns; full history remains in DB.",
		OperationID: "compactPlaygroundSession",
		Tags:        []string{"PlayGround"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{sessionIDParam},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Compaction result", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})

	s.registerRoute(http.MethodPost, "/api/v1/playground/sessions/{id}/run", deps.withPerm("chat.execute")(http.HandlerFunc(handlers.RunChatSession)), nil)

	s.registerRoute(http.MethodPost, "/api/v1/playground/sessions/{id}/messages", deps.withAuth(http.HandlerFunc(handlers.PostChatMessage)), &docs.Route{
		Summary:     "Post message",
		Description: "Adds a user message to the session.",
		OperationID: "postPlaygroundMessage",
		Tags:        []string{"PlayGround"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{sessionIDParam},
		Responses: map[int]docs.Response{
			http.StatusCreated:      {Description: "Created", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})

	s.registerRoute(http.MethodPost, "/api/v1/playground/sessions", deps.withAuth(http.HandlerFunc(handlers.CreateChatSession)), &docs.Route{
		Summary:     "Create PlayGround session",
		Description: "Starts a new conversation with an agent or LLM.",
		OperationID: "createPlaygroundSession",
		Tags:        []string{"PlayGround"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		RequestBody: &docs.RequestBody{Description: "agent_id or llm_id and optional title", Required: true, Value: docs.GenericObject()},
		Responses: map[int]docs.Response{
			http.StatusCreated:      {Description: "Created", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})
}
