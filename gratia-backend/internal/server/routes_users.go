package server

import (
	"net/http"

	"github.com/getkin/kin-openapi/openapi3"

	"gratia/internal/docs"
	"gratia/internal/handlers"
)

// registerUserRoutes wires user CRUD plus the API key regeneration endpoint.
// /users/{id}/api-key/regenerate is registered BEFORE /users/{id} on purpose:
// chi matches longest-prefix-first, but explicit ordering avoids surprises if
// the routing semantics ever change.
func (s *Server) registerUserRoutes(deps routeDeps) {
	userIDParam := docs.PathParam("id", "Identificador del usuario")

	// Self-service profile/preferences (not admin) — registered before /{id}
	// so chi's longest-prefix match resolves /me to the own-profile handler.
	s.registerRoute(http.MethodGet, "/api/v1/users/me/data-export", deps.withAuth(http.HandlerFunc(handlers.ExportMyData)), nil)
	s.registerRoute(http.MethodPatch, "/api/v1/users/me", deps.withAuth(http.HandlerFunc(handlers.PatchCurrentUser)), &docs.Route{
		Summary:     "Actualizar perfil propio",
		Description: "Actualiza nombre, password y preferencias de chat del usuario autenticado (self-service).",
		OperationID: "patchCurrentUser",
		Tags:        []string{"Users"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		RequestBody: &docs.RequestBody{Description: "Datos a actualizar", Required: true, Value: &handlers.MeProfilePatch{}},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Usuario actualizado", Value: docs.GenericObject()},
			http.StatusBadRequest:   docs.BadRequest(),
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})

	s.registerRoute(http.MethodPost, "/api/v1/users", deps.withPerm("users.manage")(http.HandlerFunc(handlers.CreateUser)), &docs.Route{
		Summary:     "Crear usuario",
		Description: "Crea un usuario y su API key por defecto (solo admin).",
		OperationID: "createUser",
		Tags:        []string{"Users"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{
			http.StatusCreated:      {Description: "Usuario creado", Value: docs.GenericObject()},
			http.StatusForbidden:    docs.AdminRequired(),
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})

	s.registerRoute(http.MethodGet, "/api/v1/users", deps.withPerm("users.read")(http.HandlerFunc(handlers.ListUsers)), &docs.Route{
		Summary:     "Listar usuarios",
		Description: "Devuelve la lista de usuarios registrados.",
		OperationID: "listUsers",
		Tags:        []string{"Users"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Colecci?n de usuarios", Value: docs.GenericArray()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})

	s.registerRoute(http.MethodPost, "/api/v1/users/{id}/api-key/regenerate", deps.withPerm("users.manage")(http.HandlerFunc(handlers.RegenerateUserAPIKey)), &docs.Route{
		Summary:     "Regenerar API key de usuario",
		Description: "Invalida las claves activas del usuario y devuelve una nueva (solo admin, visible una vez).",
		OperationID: "regenerateUserAPIKey",
		Tags:        []string{"Users"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{userIDParam},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Nueva API key", Value: docs.GenericObject()},
			http.StatusForbidden:    docs.AdminRequired(),
			http.StatusNotFound:     {Description: "Usuario inexistente", Value: docs.ErrorSchema()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})

	s.registerRoute(http.MethodGet, "/api/v1/users/{id}/data-export", deps.withPerm("users.read")(http.HandlerFunc(handlers.ExportUserData)), nil)
	s.registerRoute(http.MethodGet, "/api/v1/users/{id}/usage", deps.withPerm("users.read")(http.HandlerFunc(handlers.UserUsage)), nil)

	s.registerRoute(http.MethodGet, "/api/v1/users/{id}", deps.withPerm("users.read")(http.HandlerFunc(handlers.GetUser)), &docs.Route{
		Summary:     "Obtener usuario",
		Description: "Devuelve el detalle de un usuario.",
		OperationID: "getUser",
		Tags:        []string{"Users"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{userIDParam},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Detalle de usuario", Value: docs.GenericObject()},
			http.StatusNotFound:     {Description: "Usuario inexistente", Value: docs.ErrorSchema()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})

	s.registerRoute(http.MethodPut, "/api/v1/users/{id}", deps.withPerm("users.manage")(http.HandlerFunc(handlers.UpdateUser)), &docs.Route{
		Summary:     "Actualizar usuario",
		Description: "Modifica los datos de un usuario.",
		OperationID: "updateUser",
		Tags:        []string{"Users"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{userIDParam},
		RequestBody: &docs.RequestBody{Description: "Datos a actualizar", Required: true, Value: docs.GenericObject()},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Usuario actualizado", Value: docs.GenericObject()},
			http.StatusBadRequest:   docs.BadRequest(),
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})

	s.registerRoute(http.MethodDelete, "/api/v1/users/{id}", deps.withPerm("users.manage")(http.HandlerFunc(handlers.DeleteUser)), &docs.Route{
		Summary:     "Eliminar usuario",
		Description: "Elimina un usuario del sistema.",
		OperationID: "deleteUser",
		Tags:        []string{"Users"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{userIDParam},
		Responses: map[int]docs.Response{
			http.StatusNoContent:    {Description: "Usuario eliminado"},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})
}
