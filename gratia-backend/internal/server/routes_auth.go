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
	s.registerRoute(http.MethodPost, "/api/v1/auth/register", deps.withAdmin(gratiamiddleware.RegisterAuditLogger(handlers.RegisterHandler(deps.queries, deps.tokenSvc))), &docs.Route{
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
}
