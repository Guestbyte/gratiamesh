package server

import (
	"net/http"

	"github.com/getkin/kin-openapi/openapi3"

	"gratia/internal/docs"
	"gratia/internal/handlers"
)

func (s *Server) registerRBACRoutes(deps routeDeps) {
	s.registerRoute(http.MethodGet, "/api/v1/rbac/permissions", deps.withAuth(http.HandlerFunc(handlers.ListRBACPermissions)), &docs.Route{
		Summary:     "List permission catalog",
		OperationID: "listRBACPermissions",
		Tags:        []string{"RBAC"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{
			http.StatusOK: {Description: "Permissions", Value: docs.GenericArray()},
		},
	})
	s.registerRoute(http.MethodGet, "/api/v1/rbac/roles", deps.withAuth(http.HandlerFunc(handlers.ListRBACRoles)), &docs.Route{
		Summary:     "List roles",
		OperationID: "listRBACRoles",
		Tags:        []string{"RBAC"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{
			http.StatusOK: {Description: "Roles", Value: docs.GenericArray()},
		},
	})
	s.registerRoute(http.MethodPost, "/api/v1/rbac/roles", deps.withPerm("rbac.manage")(http.HandlerFunc(handlers.CreateRBACRole)), &docs.Route{
		Summary:     "Create custom role",
		OperationID: "createRBACRole",
		Tags:        []string{"RBAC"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{
			http.StatusCreated: {Description: "Created", Value: docs.GenericObject()},
		},
	})
	s.registerRoute(http.MethodGet, "/api/v1/rbac/roles/{id}", deps.withAuth(http.HandlerFunc(handlers.GetRBACRole)), &docs.Route{
		Summary:     "Get role",
		OperationID: "getRBACRole",
		Tags:        []string{"RBAC"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{docs.PathParam("id", "Role ID")},
		Responses: map[int]docs.Response{
			http.StatusOK: {Description: "Role", Value: docs.GenericObject()},
		},
	})
	s.registerRoute(http.MethodPatch, "/api/v1/rbac/roles/{id}", deps.withPerm("rbac.manage")(http.HandlerFunc(handlers.PatchRBACRole)), &docs.Route{
		Summary:     "Update custom role",
		OperationID: "patchRBACRole",
		Tags:        []string{"RBAC"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{docs.PathParam("id", "Role ID")},
		Responses: map[int]docs.Response{
			http.StatusOK: {Description: "Updated", Value: docs.GenericObject()},
		},
	})
	s.registerRoute(http.MethodPut, "/api/v1/rbac/roles/{id}/permissions", deps.withPerm("rbac.manage")(http.HandlerFunc(handlers.PutRBACRolePermissions)), &docs.Route{
		Summary:     "Replace role permissions",
		OperationID: "putRBACRolePermissions",
		Tags:        []string{"RBAC"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{docs.PathParam("id", "Role ID")},
		Responses: map[int]docs.Response{
			http.StatusOK: {Description: "Updated", Value: docs.GenericObject()},
		},
	})
	s.registerRoute(http.MethodDelete, "/api/v1/rbac/roles/{id}", deps.withPerm("rbac.manage")(http.HandlerFunc(handlers.DeleteRBACRole)), &docs.Route{
		Summary:     "Delete custom role",
		OperationID: "deleteRBACRole",
		Tags:        []string{"RBAC"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{docs.PathParam("id", "Role ID")},
		Responses: map[int]docs.Response{
			http.StatusNoContent: {Description: "Deleted"},
		},
	})

	s.registerRoute(http.MethodGet, "/api/v1/users/{id}/roles", deps.withAuth(http.HandlerFunc(handlers.GetUserRoles)), &docs.Route{
		Summary:     "List user roles",
		OperationID: "getUserRoles",
		Tags:        []string{"RBAC", "Users"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{docs.PathParam("id", "User ID")},
		Responses: map[int]docs.Response{
			http.StatusOK: {Description: "Roles", Value: docs.GenericArray()},
		},
	})
	s.registerRoute(http.MethodPut, "/api/v1/users/{id}/roles", deps.withAuth(http.HandlerFunc(handlers.PutUserRoles)), &docs.Route{
		Summary:     "Replace user roles",
		OperationID: "putUserRoles",
		Tags:        []string{"RBAC", "Users"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{docs.PathParam("id", "User ID")},
		Responses: map[int]docs.Response{
			http.StatusOK: {Description: "Roles", Value: docs.GenericArray()},
		},
	})

	// User groups (P1)
	s.registerRoute(http.MethodGet, "/api/v1/rbac/groups", deps.withAuth(http.HandlerFunc(handlers.ListUserGroups)), &docs.Route{
		Summary:     "List user groups",
		OperationID: "listUserGroups",
		Tags:        []string{"RBAC"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{
			http.StatusOK: {Description: "Groups", Value: docs.GenericArray()},
		},
	})
	s.registerRoute(http.MethodPost, "/api/v1/rbac/groups", deps.withAuth(http.HandlerFunc(handlers.CreateUserGroup)), &docs.Route{
		Summary:     "Create user group",
		OperationID: "createUserGroup",
		Tags:        []string{"RBAC"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{
			http.StatusCreated: {Description: "Created", Value: docs.GenericObject()},
		},
	})
	s.registerRoute(http.MethodGet, "/api/v1/rbac/groups/{id}", deps.withAuth(http.HandlerFunc(handlers.GetUserGroup)), &docs.Route{
		Summary:     "Get user group",
		OperationID: "getUserGroup",
		Tags:        []string{"RBAC"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{docs.PathParam("id", "Group ID")},
		Responses: map[int]docs.Response{
			http.StatusOK: {Description: "Group", Value: docs.GenericObject()},
		},
	})
	s.registerRoute(http.MethodPatch, "/api/v1/rbac/groups/{id}", deps.withAuth(http.HandlerFunc(handlers.PatchUserGroup)), &docs.Route{
		Summary:     "Update user group",
		OperationID: "patchUserGroup",
		Tags:        []string{"RBAC"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{docs.PathParam("id", "Group ID")},
		Responses: map[int]docs.Response{
			http.StatusOK: {Description: "Updated", Value: docs.GenericObject()},
		},
	})
	s.registerRoute(http.MethodDelete, "/api/v1/rbac/groups/{id}", deps.withAuth(http.HandlerFunc(handlers.DeleteUserGroup)), &docs.Route{
		Summary:     "Delete user group",
		OperationID: "deleteUserGroup",
		Tags:        []string{"RBAC"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{docs.PathParam("id", "Group ID")},
		Responses: map[int]docs.Response{
			http.StatusNoContent: {Description: "Deleted"},
		},
	})
	s.registerRoute(http.MethodGet, "/api/v1/rbac/groups/{id}/members", deps.withAuth(http.HandlerFunc(handlers.ListUserGroupMembers)), &docs.Route{
		Summary:     "List group members",
		OperationID: "listUserGroupMembers",
		Tags:        []string{"RBAC"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{docs.PathParam("id", "Group ID")},
		Responses: map[int]docs.Response{
			http.StatusOK: {Description: "Members", Value: docs.GenericArray()},
		},
	})
	s.registerRoute(http.MethodPut, "/api/v1/rbac/groups/{id}/members", deps.withAuth(http.HandlerFunc(handlers.PutUserGroupMembers)), &docs.Route{
		Summary:     "Replace group members",
		OperationID: "putUserGroupMembers",
		Tags:        []string{"RBAC"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{docs.PathParam("id", "Group ID")},
		Responses: map[int]docs.Response{
			http.StatusOK: {Description: "Members", Value: docs.GenericArray()},
		},
	})
	s.registerRoute(http.MethodPut, "/api/v1/rbac/groups/{id}/roles", deps.withAuth(http.HandlerFunc(handlers.PutUserGroupRoles)), &docs.Route{
		Summary:     "Replace group roles",
		OperationID: "putUserGroupRoles",
		Tags:        []string{"RBAC"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{docs.PathParam("id", "Group ID")},
		Responses: map[int]docs.Response{
			http.StatusOK: {Description: "Group", Value: docs.GenericObject()},
		},
	})
}
