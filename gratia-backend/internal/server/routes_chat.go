package server

import (
	"net/http"

	"github.com/getkin/kin-openapi/openapi3"

	"gratia/internal/docs"
	"gratia/internal/handlers"
)

// registerChatRoutes wires the stable public chat API aliases under
// /api/v1/chat/* used by the end-user shell (/app). The same handlers are
// reused: these are thin alias routes so the white-label product never leaks
// the "playground" naming into the client (docs/PLAN_END_USER_CHAT.md D10).
//
// Historical note: /api/v1/chat/sessions once existed and was renamed to
// /api/v1/playground/sessions for the admin harness. We reintroduce a
// scoped, stable subset here for the end-user product.
func (s *Server) registerChatRoutes(deps routeDeps) {
	sessionIDParam := docs.PathParam("id", "Session identifier")

	s.registerRoute(http.MethodGet, "/api/v1/chat/sessions", deps.withAuth(http.HandlerFunc(handlers.ListChatSessions)), &docs.Route{
		Summary:     "List chat sessions",
		Description: "Returns chat sessions for the authenticated user (end-user UI).",
		OperationID: "listChatSessions",
		Tags:        []string{"Chat"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Session collection", Value: docs.GenericArray()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})

	s.registerRoute(http.MethodPost, "/api/v1/chat/sessions", deps.withAuth(http.HandlerFunc(handlers.CreateChatSession)), &docs.Route{
		Summary:     "Create chat session",
		Description: "Starts a new conversation with an agent or LLM (end-user UI).",
		OperationID: "createChatSession",
		Tags:        []string{"Chat"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		RequestBody: &docs.RequestBody{Description: "agent_id or llm_id and optional title", Required: true, Value: docs.GenericObject()},
		Responses: map[int]docs.Response{
			http.StatusCreated:      {Description: "Created", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})

	s.registerRoute(http.MethodGet, "/api/v1/chat/sessions/{id}", deps.withAuth(http.HandlerFunc(handlers.GetChatSession)), &docs.Route{
		Summary:     "Get chat session",
		Description: "Returns a chat session (end-user UI).",
		OperationID: "getChatSession",
		Tags:        []string{"Chat"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{sessionIDParam},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Session detail", Value: docs.GenericObject()},
			http.StatusNotFound:     {Description: "Not found", Value: docs.ErrorSchema()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})

	s.registerRoute(http.MethodPatch, "/api/v1/chat/sessions/{id}", deps.withAuth(http.HandlerFunc(handlers.PatchChatSession)), &docs.Route{
		Summary:     "Update chat session",
		Description: "Updates a chat session title (end-user UI).",
		OperationID: "patchChatSession",
		Tags:        []string{"Chat"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{sessionIDParam},
		Responses: map[int]docs.Response{
			http.StatusNoContent:    {Description: "Updated"},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})

	s.registerRoute(http.MethodDelete, "/api/v1/chat/sessions/{id}", deps.withAuth(http.HandlerFunc(handlers.DeleteChatSession)), &docs.Route{
		Summary:     "Delete chat session",
		Description: "Deletes a chat session and its messages (end-user UI).",
		OperationID: "deleteChatSession",
		Tags:        []string{"Chat"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{sessionIDParam},
		Responses: map[int]docs.Response{
			http.StatusNoContent:    {Description: "Deleted"},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})

	s.registerRoute(http.MethodGet, "/api/v1/chat/sessions/{id}/messages", deps.withAuth(http.HandlerFunc(handlers.ListChatMessagesEnhanced)), &docs.Route{
		Summary:     "List chat messages",
		Description: "Returns enriched messages for a chat session (end-user UI).",
		OperationID: "listChatMessages",
		Tags:        []string{"Chat"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{sessionIDParam},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Messages", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})

	s.registerRoute(http.MethodPost, "/api/v1/chat/sessions/{id}/run", deps.withAuth(http.HandlerFunc(handlers.RunChatSession)), nil)

	s.registerRoute(http.MethodPost, "/api/v1/chat/sessions/{id}/attachments", deps.withAuth(http.HandlerFunc(handlers.UploadChatAttachment)), nil)

	s.registerRoute(http.MethodGet, "/api/v1/chat/attachments/{id}", deps.withAuth(http.HandlerFunc(handlers.GetChatAttachment)), nil)

	s.registerRoute(http.MethodPatch, "/api/v1/chat/sessions/{id}/messages/{msgId}", deps.withAuth(http.HandlerFunc(handlers.UpdateChatMessage)), &docs.Route{
		Summary:     "Update chat message",
		Description: "Rewrites a message's content (edit-and-regenerate, end-user UI).",
		OperationID: "updateChatMessage",
		Tags:        []string{"Chat"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Updated message", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})

	s.registerRoute(http.MethodPost, "/api/v1/chat/sessions/{id}/truncate", deps.withAuth(http.HandlerFunc(handlers.TruncateChatMessages)), &docs.Route{
		Summary:     "Truncate chat messages",
		Description: "Deletes all messages after a user message to fork/regenerate a conversation (end-user UI).",
		OperationID: "truncateChatMessages",
		Tags:        []string{"Chat"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Truncated", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})
}
