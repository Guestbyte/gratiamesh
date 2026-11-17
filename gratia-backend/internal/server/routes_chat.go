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
	documentIDParam := docs.PathParam("id", "Personal document identifier")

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

	s.registerRoute(http.MethodPost, "/api/v1/chat/sessions/{id}/run", deps.withPerm("chat.execute")(http.HandlerFunc(handlers.RunChatSession)), nil)

	s.registerRoute(http.MethodPost, "/api/v1/chat/sessions/{id}/attachments", deps.withAuth(http.HandlerFunc(handlers.UploadChatAttachment)), nil)

	s.registerRoute(http.MethodGet, "/api/v1/chat/attachments/{id}", deps.withAuth(http.HandlerFunc(handlers.GetChatAttachment)), nil)

	s.registerRoute(http.MethodPost, "/api/v1/chat/messages/{msgId}/feedback", deps.withAuth(http.HandlerFunc(handlers.UpsertChatMessageFeedback)), &docs.Route{
		Tags:        []string{"Chat"},
		Summary:     "Thumb up/down on an assistant message",
		Description: "Upsert rating 1|-1 for the current user; omit rating to clear. Session owner only.",
	})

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

	s.registerRoute(http.MethodPost, "/api/v1/chat/my-documents", deps.withAuth(http.HandlerFunc(handlers.UploadMyKnowledge)), &docs.Route{
		Summary:     "Upload personal document",
		Description: "Uploads a document to the authenticated user's personal RAG corpus (Mis Documentos).",
		OperationID: "uploadMyDocument",
		Tags:        []string{"Chat"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{
			http.StatusAccepted:     {Description: "Queued for ingest", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})

	s.registerRoute(http.MethodGet, "/api/v1/chat/my-documents", deps.withAuth(http.HandlerFunc(handlers.ListMyKnowledge)), &docs.Route{
		Summary:     "List personal documents",
		Description: "Lists the authenticated user's personal documents.",
		OperationID: "listMyDocuments",
		Tags:        []string{"Chat"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Document collection", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})

	s.registerRoute(http.MethodGet, "/api/v1/chat/my-documents/{id}/file", deps.withAuth(http.HandlerFunc(handlers.GetMyKnowledgeFile)), &docs.Route{
		Summary:     "Download/preview personal document",
		Description: "Streams a personal document (inline preview for images/PDF; ?download=1 forces a download).",
		OperationID: "getMyDocumentFile",
		Tags:        []string{"Chat"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{documentIDParam},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "File stream"},
			http.StatusNotFound:     {Description: "Not found", Value: docs.ErrorSchema()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})

	s.registerRoute(http.MethodDelete, "/api/v1/chat/my-documents/{id}", deps.withAuth(http.HandlerFunc(handlers.DeleteMyKnowledge)), &docs.Route{
		Summary:     "Delete personal document",
		Description: "Deletes the authenticated user's personal document (row + object storage).",
		OperationID: "deleteMyDocument",
		Tags:        []string{"Chat"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Deleted", Value: docs.GenericObject()},
			http.StatusNotFound:     {Description: "Not found", Value: docs.ErrorSchema()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})
}
