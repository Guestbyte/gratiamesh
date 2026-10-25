package server

import (
	"net/http"

	"github.com/getkin/kin-openapi/openapi3"

	"gratia/internal/docs"
	"gratia/internal/handlers"
	gratiamiddleware "gratia/internal/middleware"
)

func (s *Server) registerOIDCRoutes(deps routeDeps) {
	idParam := docs.PathParam("id", "OIDC provider UUID")

	s.registerRoute(http.MethodGet, "/api/v1/auth/oidc/providers", handlers.ListPublicOIDCProviders(deps.queries), &docs.Route{
		Summary:     "List enabled SSO providers",
		Description: "Public: id, name, display_name, is_default, sort_order, email_domains for login buttons.",
		OperationID: "listPublicOIDCProviders",
		Tags:        []string{"Auth"},
		Responses: map[int]docs.Response{
			http.StatusOK: {Description: "Enabled providers", Value: docs.GenericObject()},
		},
	})

	s.registerRoute(http.MethodGet, "/api/v1/auth/oidc/start", gratiamiddleware.LoginAuditLogger(handlers.StartOIDC(deps.queries)), &docs.Route{
		Summary:     "Start OIDC Authorization Code + PKCE",
		Description: "302 to the IdP authorize endpoint.",
		OperationID: "startOIDC",
		Tags:        []string{"Auth"},
		Responses: map[int]docs.Response{
			http.StatusFound: {Description: "Redirect to IdP"},
		},
	})

	s.registerRoute(http.MethodGet, "/api/v1/auth/oidc/callback", gratiamiddleware.LoginAuditLogger(handlers.CallbackOIDC(deps.queries, deps.tokenSvc)), &docs.Route{
		Summary:     "OIDC callback",
		Description: "Exchanges code+PKCE, provisions or links the user, sets the Gratia session cookie.",
		OperationID: "callbackOIDC",
		Tags:        []string{"Auth"},
		Responses: map[int]docs.Response{
			http.StatusFound: {Description: "Redirect to /admin or /app"},
		},
	})

	s.registerRoute(http.MethodGet, "/api/v1/auth/oidc/resume", handlers.ResumeOIDC(deps.queries), &docs.Route{
		Summary:     "Silent SSO resume from hint cookie",
		OperationID: "resumeOIDC",
		Tags:        []string{"Auth"},
		Responses: map[int]docs.Response{
			http.StatusFound: {Description: "Redirect to IdP or login"},
		},
	})

	s.registerRoute(http.MethodPost, "/api/v1/auth/oidc/clear-hint", handlers.ClearOIDCHint(), &docs.Route{
		Summary:     "Clear last-IdP hint cookie",
		OperationID: "clearOIDCHint",
		Tags:        []string{"Auth"},
		Responses: map[int]docs.Response{
			http.StatusNoContent: {Description: "Hint cleared"},
		},
	})

	s.registerRoute(http.MethodGet, "/api/v1/admin/oidc/status", deps.withPerm("settings.read")(http.HandlerFunc(handlers.OIDCStatus)), &docs.Route{
		Summary:     "SSO kill-switch and default redirect URI",
		OperationID: "oidcStatus",
		Tags:        []string{"OIDC"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{
			http.StatusOK: {Description: "Status", Value: docs.GenericObject()},
		},
	})

	s.registerRoute(http.MethodGet, "/api/v1/admin/oidc/providers", deps.withPerm("settings.read")(handlers.ListAdminOIDCProviders(deps.queries)), &docs.Route{
		Summary:     "List OIDC providers (admin)",
		OperationID: "listOIDCProviders",
		Tags:        []string{"OIDC"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{
			http.StatusOK: {Description: "Providers", Value: docs.GenericObject()},
		},
	})

	s.registerRoute(http.MethodPost, "/api/v1/admin/oidc/providers", deps.withPerm("settings.manage")(handlers.CreateAdminOIDCProvider(deps.queries)), &docs.Route{
		Summary:     "Create OIDC provider",
		OperationID: "createOIDCProvider",
		Tags:        []string{"OIDC"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{
			http.StatusCreated: {Description: "Created", Value: docs.GenericObject()},
		},
	})

	s.registerRoute(http.MethodGet, "/api/v1/admin/oidc/providers/{id}", deps.withPerm("settings.read")(handlers.GetAdminOIDCProvider(deps.queries)), &docs.Route{
		Summary:     "Get OIDC provider",
		OperationID: "getOIDCProvider",
		Tags:        []string{"OIDC"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{idParam},
		Responses: map[int]docs.Response{
			http.StatusOK: {Description: "Provider", Value: docs.GenericObject()},
		},
	})

	s.registerRoute(http.MethodPut, "/api/v1/admin/oidc/providers/{id}", deps.withPerm("settings.manage")(handlers.UpdateAdminOIDCProvider(deps.queries)), &docs.Route{
		Summary:     "Update OIDC provider",
		OperationID: "updateOIDCProvider",
		Tags:        []string{"OIDC"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{idParam},
		Responses: map[int]docs.Response{
			http.StatusOK: {Description: "Updated", Value: docs.GenericObject()},
		},
	})

	s.registerRoute(http.MethodDelete, "/api/v1/admin/oidc/providers/{id}", deps.withPerm("settings.manage")(handlers.DeleteAdminOIDCProvider(deps.queries)), &docs.Route{
		Summary:     "Delete OIDC provider",
		OperationID: "deleteOIDCProvider",
		Tags:        []string{"OIDC"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{idParam},
		Responses: map[int]docs.Response{
			http.StatusNoContent: {Description: "Deleted"},
		},
	})

	s.registerRoute(http.MethodGet, "/api/v1/admin/oidc/providers/{id}/maps", deps.withPerm("settings.read")(handlers.ListAdminOIDCMaps(deps.queries)), &docs.Route{
		Summary:     "List IdP → RBAC maps",
		OperationID: "listOIDCMaps",
		Tags:        []string{"OIDC"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{idParam},
		Responses: map[int]docs.Response{
			http.StatusOK: {Description: "Maps", Value: docs.GenericObject()},
		},
	})

	s.registerRoute(http.MethodPut, "/api/v1/admin/oidc/providers/{id}/maps", deps.withPerm("rbac.manage")(handlers.PutAdminOIDCMaps(deps.queries)), &docs.Route{
		Summary:     "Replace IdP → RBAC maps",
		OperationID: "putOIDCMaps",
		Tags:        []string{"OIDC"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{idParam},
		Responses: map[int]docs.Response{
			http.StatusOK: {Description: "Maps", Value: docs.GenericObject()},
		},
	})

	s.registerRoute(http.MethodPost, "/api/v1/admin/oidc/test", deps.withPerm("settings.manage")(handlers.TestAdminOIDCProvider(deps.queries)), &docs.Route{
		Summary:     "Test OIDC discovery (issuer in body)",
		OperationID: "testOIDCDiscovery",
		Tags:        []string{"OIDC"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{
			http.StatusOK: {Description: "Discovery", Value: docs.GenericObject()},
		},
	})

	s.registerRoute(http.MethodPost, "/api/v1/admin/oidc/providers/{id}/test", deps.withPerm("settings.manage")(handlers.TestAdminOIDCProvider(deps.queries)), &docs.Route{
		Summary:     "Test OIDC discovery for a saved provider",
		OperationID: "testOIDCProvider",
		Tags:        []string{"OIDC"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{idParam},
		Responses: map[int]docs.Response{
			http.StatusOK: {Description: "Discovery", Value: docs.GenericObject()},
		},
	})
}
