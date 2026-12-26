package server

import (
	"net/http"

	"github.com/getkin/kin-openapi/openapi3"

	"gratia/internal/docs"
	"gratia/internal/handlers"
	gratiamiddleware "gratia/internal/middleware"
)

// registerAuthRoutes wires register (admin-only), login, logout, and /me.
// Login/logout are public. Register requires an authenticated admin (no open self-signup).
func (s *Server) registerAuthRoutes(deps routeDeps) {
	s.registerRoute(http.MethodPost, "/api/v1/auth/register", deps.withPerm("users.manage")(gratiamiddleware.RegisterAuditLogger(handlers.RegisterHandler(deps.queries, deps.tokenSvc))), &docs.Route{
		Summary:     "Registrar usuario",
		Description: "Crea un usuario (solo admin autenticado; no hay self-signup público).",
		OperationID: "registerUser",
		Tags:        []string{"Auth"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		RequestBody: &docs.RequestBody{Description: "Credenciales y datos opcionales", Required: true, Value: &handlers.AuthRequest{}},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Usuario registrado", Value: &handlers.AuthResponse{}},
			http.StatusBadRequest:   docs.BadRequest(),
			http.StatusConflict:     {Description: "Usuario existente", Value: docs.ErrorSchema()},
			http.StatusUnauthorized: docs.AuthRequired(),
			http.StatusForbidden:    docs.AdminRequired(),
		},
	})

	s.registerRoute(http.MethodPost, "/api/v1/auth/login", gratiamiddleware.LoginAuditLogger(handlers.LoginHandler(deps.queries, deps.tokenSvc)), &docs.Route{
		Summary:     "Login",
		Description: "Autenticaci?n de usuario y emisi?n de tokens.",
		OperationID: "loginUser",
		Tags:        []string{"Auth"},
		RequestBody: &docs.RequestBody{Description: "Credenciales de acceso", Required: true, Value: &handlers.AuthRequest{}},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Sesi?n iniciada", Value: &handlers.AuthResponse{}},
			http.StatusUnauthorized: {Description: "Credenciales inv?lidas", Value: docs.ErrorSchema()},
		},
	})

	s.registerRoute(http.MethodPost, "/api/v1/auth/logout", gratiamiddleware.LogoutAuditLogger(http.HandlerFunc(handlers.LogoutHandler)), &docs.Route{
		Summary:     "Logout",
		Description: "Revoca la cookie de autenticaci?n actual.",
		OperationID: "logoutUser",
		Tags:        []string{"Auth"},
		Responses: map[int]docs.Response{
			http.StatusOK: {Description: "Sesi?n cerrada", Value: docs.GenericObject()},
		},
	})

	s.registerRoute(http.MethodPost, "/api/v1/auth/refresh", handlers.RefreshHandler(deps.queries, deps.tokenSvc), &docs.Route{
		Summary:     "Refresh access token",
		Description: "Exchanges a refresh JWT for a new access token and rotated refresh token.",
		OperationID: "refreshToken",
		Tags:        []string{"Auth"},
		RequestBody: &docs.RequestBody{Description: "Refresh token", Required: true, Value: &handlers.RefreshRequest{}},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Tokens renovados", Value: &handlers.AuthResponse{}},
			http.StatusBadRequest:   docs.BadRequest(),
			http.StatusUnauthorized: {Description: "Refresh inválido", Value: docs.ErrorSchema()},
		},
	})

	s.registerRoute(http.MethodGet, "/api/v1/auth/me", deps.withAuth(handlers.MeHandler(deps.queries)), &docs.Route{
		Summary:     "Usuario autenticado",
		Description: "Devuelve los datos del usuario autenticado.",
		OperationID: "getCurrentUser",
		Tags:        []string{"Auth"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Datos del usuario", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})

	s.registerRoute(http.MethodPost, "/api/v1/auth/api-key/regenerate", deps.withAuth(handlers.RegenerateMyAPIKeyHandler(deps.queries)), &docs.Route{
		Summary:     "Regenerate own API key",
		Description: "Invalidates existing user API keys and returns a new sl_* key (shown once).",
		OperationID: "regenerateMyAPIKey",
		Tags:        []string{"Auth"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Nueva API key", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})

	// Scoped API keys (Phase 1)
	keyIDParam := docs.PathParam("id", "API key UUID")
	s.registerRoute(http.MethodGet, "/api/v1/auth/api-keys", deps.withAuth(http.HandlerFunc(handlers.ListMyAPIKeys)), &docs.Route{
		Summary: "List own API keys", OperationID: "listMyAPIKeys", Tags: []string{"Auth"},
		Security: []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{http.StatusOK: {Description: "API keys", Value: docs.GenericObject()}, http.StatusUnauthorized: docs.AuthRequired()},
	})
	s.registerRoute(http.MethodPost, "/api/v1/auth/api-keys", deps.withAuth(http.HandlerFunc(handlers.CreateMyAPIKey)), &docs.Route{
		Summary: "Create scoped API key", OperationID: "createMyAPIKey", Tags: []string{"Auth"},
		Security: []openapi3.SecurityRequirement{docs.BearerRequirement()},
		RequestBody: &docs.RequestBody{Description: "Scoped key parameters", Required: true, Value: docs.GenericObject()},
		Responses: map[int]docs.Response{http.StatusCreated: {Description: "Created API key", Value: docs.GenericObject()}, http.StatusBadRequest: docs.BadRequest(), http.StatusUnauthorized: docs.AuthRequired()},
	})
	s.registerRoute(http.MethodDelete, "/api/v1/auth/api-keys/{id}", deps.withAuth(http.HandlerFunc(handlers.RevokeMyAPIKey)), &docs.Route{
		Summary: "Revoke own API key", OperationID: "revokeMyAPIKey", Tags: []string{"Auth"},
		Security: []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters: openapi3.Parameters{keyIDParam},
		Responses: map[int]docs.Response{http.StatusNoContent: {Description: "Revoked"}, http.StatusUnauthorized: docs.AuthRequired()},
	})

	// OAuth 2.0 Authorization Code + PKCE IdP (Phase 2)
	s.registerRoute(http.MethodGet, "/.well-known/oauth-authorization-server", http.HandlerFunc(handlers.OAuthMetadataHandler), &docs.Route{
		Summary: "OAuth 2.0 Authorization Server Metadata (RFC 8414)", OperationID: "oauthServerMetadata", Tags: []string{"OAuth"},
		Responses: map[int]docs.Response{http.StatusOK: {Description: "Metadata", Value: docs.GenericObject()}},
	})
	s.registerRoute(http.MethodGet, "/api/v1/oauth/authorize", handlers.OAuthAuthorizeHandler(deps.queries, deps.tokenSvc), &docs.Route{
		Summary: "OAuth 2.0 Authorize (consent screen)", OperationID: "oauthAuthorizeGet", Tags: []string{"OAuth"},
		Responses: map[int]docs.Response{http.StatusOK: {Description: "Consent HTML"}, http.StatusFound: {Description: "Redirect"}},
	})
	s.registerRoute(http.MethodPost, "/api/v1/oauth/authorize", handlers.OAuthAuthorizeHandler(deps.queries, deps.tokenSvc), &docs.Route{
		Summary: "OAuth 2.0 Authorize (issue PKCE code)", OperationID: "oauthAuthorizePost", Tags: []string{"OAuth"},
		Responses: map[int]docs.Response{http.StatusFound: {Description: "Redirect with authorization code"}, http.StatusBadRequest: docs.BadRequest()},
	})
	s.registerRoute(http.MethodPost, "/api/v1/oauth/token", handlers.OAuthTokenHandler(deps.queries, deps.tokenSvc), &docs.Route{
		Summary: "OAuth 2.0 Token (PKCE exchange & refresh rotation)", OperationID: "oauthToken", Tags: []string{"OAuth"},
		Responses: map[int]docs.Response{http.StatusOK: {Description: "Tokens", Value: docs.GenericObject()}, http.StatusBadRequest: docs.BadRequest()},
	})
	s.registerRoute(http.MethodPost, "/api/v1/oauth/revoke", http.HandlerFunc(handlers.OAuthRevokeHandler), &docs.Route{
		Summary: "OAuth 2.0 Token Revocation (RFC 7009)", OperationID: "oauthRevoke", Tags: []string{"OAuth"},
		Responses: map[int]docs.Response{http.StatusOK: {Description: "Revoked"}},
	})

	// Admin OAuth Clients CRUD
	oauthClientIDParam := docs.PathParam("id", "OAuth client UUID")
	s.registerRoute(http.MethodGet, "/api/v1/admin/oauth-clients", deps.withPerm("settings.manage")(http.HandlerFunc(handlers.ListOAuthClients)), &docs.Route{
		Summary: "List OAuth clients", OperationID: "listOAuthClients", Tags: []string{"OAuth"},
		Security: []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{http.StatusOK: {Description: "Clients", Value: docs.GenericObject()}, http.StatusUnauthorized: docs.AuthRequired()},
	})
	s.registerRoute(http.MethodPost, "/api/v1/admin/oauth-clients", deps.withPerm("settings.manage")(http.HandlerFunc(handlers.CreateOAuthClient)), &docs.Route{
		Summary: "Create OAuth client", OperationID: "createOAuthClient", Tags: []string{"OAuth"},
		Security: []openapi3.SecurityRequirement{docs.BearerRequirement()},
		RequestBody: &docs.RequestBody{Description: "OAuth client config", Required: true, Value: docs.GenericObject()},
		Responses: map[int]docs.Response{http.StatusCreated: {Description: "Created", Value: docs.GenericObject()}, http.StatusBadRequest: docs.BadRequest()},
	})
	s.registerRoute(http.MethodPatch, "/api/v1/admin/oauth-clients/{id}", deps.withPerm("settings.manage")(http.HandlerFunc(handlers.PatchOAuthClient)), &docs.Route{
		Summary: "Update OAuth client", OperationID: "patchOAuthClient", Tags: []string{"OAuth"},
		Security: []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters: openapi3.Parameters{oauthClientIDParam},
		RequestBody: &docs.RequestBody{Description: "Fields to update", Required: true, Value: docs.GenericObject()},
		Responses: map[int]docs.Response{http.StatusOK: {Description: "Updated", Value: docs.GenericObject()}, http.StatusBadRequest: docs.BadRequest()},
	})
	s.registerRoute(http.MethodDelete, "/api/v1/admin/oauth-clients/{id}", deps.withPerm("settings.manage")(http.HandlerFunc(handlers.DeleteOAuthClient)), &docs.Route{
		Summary: "Delete OAuth client", OperationID: "deleteOAuthClient", Tags: []string{"OAuth"},
		Security: []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters: openapi3.Parameters{oauthClientIDParam},
		Responses: map[int]docs.Response{http.StatusNoContent: {Description: "Deleted"}},
	})
}
