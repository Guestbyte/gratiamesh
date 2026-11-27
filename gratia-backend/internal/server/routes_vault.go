package server

import (
	"net/http"

	"github.com/getkin/kin-openapi/openapi3"

	"gratia/internal/docs"
	"gratia/internal/handlers"
)

// registerVaultRoutes wires Vault secret metadata + bindings + grants (no plaintext).
func (s *Server) registerVaultRoutes(deps routeDeps) {
	secretID := docs.PathParam("id", "UUID of the vault secret")
	bindingID := docs.PathParam("id", "UUID of the vault secret binding")
	sec := []openapi3.SecurityRequirement{docs.BearerRequirement()}
	okList := map[int]docs.Response{
		http.StatusOK:           {Description: "List", Value: docs.GenericObject()},
		http.StatusUnauthorized: docs.AuthRequired(),
		http.StatusForbidden:    {Description: "Forbidden", Value: docs.ErrorSchema()},
	}
	okItem := map[int]docs.Response{
		http.StatusOK:           {Description: "Secret metadata", Value: docs.GenericObject()},
		http.StatusUnauthorized: docs.AuthRequired(),
		http.StatusNotFound:     {Description: "Not found", Value: docs.ErrorSchema()},
	}

	// Floor auth: JWT. Fine-grained secrets.* checks live in handlers (OR of codes).
	s.registerRoute(http.MethodGet, "/api/v1/vault/secrets", deps.withAuth(http.HandlerFunc(handlers.ListVaultSecrets)), &docs.Route{
		Summary: "List vault secrets", Description: "Metadata only; never returns plaintext or ciphertext.",
		OperationID: "listVaultSecrets", Tags: []string{"Vault"}, Security: sec, Responses: okList,
	})
	s.registerRoute(http.MethodPost, "/api/v1/vault/secrets", deps.withAuth(http.HandlerFunc(handlers.CreateVaultSecret)), &docs.Route{
		Summary: "Create vault secret", Description: "Accepts plaintext value once; response is metadata only.",
		OperationID: "createVaultSecret", Tags: []string{"Vault"}, Security: sec,
		RequestBody: &docs.RequestBody{Required: true, Value: docs.GenericObject()},
		Responses: map[int]docs.Response{
			http.StatusCreated:      {Description: "Created", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
			http.StatusBadRequest:   docs.BadRequest(),
		},
	})
	s.registerRoute(http.MethodGet, "/api/v1/vault/secrets/{id}", deps.withAuth(http.HandlerFunc(handlers.GetVaultSecret)), &docs.Route{
		Summary: "Get vault secret", OperationID: "getVaultSecret", Tags: []string{"Vault"},
		Security: sec, Parameters: openapi3.Parameters{secretID}, Responses: okItem,
	})
	s.registerRoute(http.MethodPost, "/api/v1/vault/secrets/{id}/rotate", deps.withAuth(http.HandlerFunc(handlers.RotateVaultSecret)), &docs.Route{
		Summary: "Rotate vault secret value", OperationID: "rotateVaultSecret", Tags: []string{"Vault"},
		Security: sec, Parameters: openapi3.Parameters{secretID},
		RequestBody: &docs.RequestBody{Required: true, Value: docs.GenericObject()},
		Responses:   okItem,
	})
	s.registerRoute(http.MethodPost, "/api/v1/vault/secrets/{id}/disable", deps.withAuth(http.HandlerFunc(handlers.DisableVaultSecret)), &docs.Route{
		Summary: "Disable vault secret", OperationID: "disableVaultSecret", Tags: []string{"Vault"},
		Security: sec, Parameters: openapi3.Parameters{secretID}, Responses: okItem,
	})
	s.registerRoute(http.MethodPost, "/api/v1/vault/secrets/{id}/enable", deps.withAuth(http.HandlerFunc(handlers.EnableVaultSecret)), &docs.Route{
		Summary: "Enable vault secret", OperationID: "enableVaultSecret", Tags: []string{"Vault"},
		Security: sec, Parameters: openapi3.Parameters{secretID}, Responses: okItem,
	})
	s.registerRoute(http.MethodDelete, "/api/v1/vault/secrets/{id}", deps.withAuth(http.HandlerFunc(handlers.DeleteVaultSecret)), &docs.Route{
		Summary: "Delete vault secret", Description: "Requires disabled + no bindings.",
		OperationID: "deleteVaultSecret", Tags: []string{"Vault"}, Security: sec,
		Parameters: openapi3.Parameters{secretID},
		Responses: map[int]docs.Response{
			http.StatusNoContent:    {Description: "Deleted"},
			http.StatusUnauthorized: docs.AuthRequired(),
			http.StatusNotFound:     {Description: "Not found", Value: docs.ErrorSchema()},
			http.StatusConflict:     {Description: "Still bound or not disabled", Value: docs.ErrorSchema()},
		},
	})

	s.registerRoute(http.MethodGet, "/api/v1/vault/secrets/{id}/bindings", deps.withAuth(http.HandlerFunc(handlers.ListVaultSecretBindings)), &docs.Route{
		Summary: "List vault secret bindings", OperationID: "listVaultSecretBindings", Tags: []string{"Vault"},
		Security: sec, Parameters: openapi3.Parameters{secretID}, Responses: okList,
	})
	s.registerRoute(http.MethodPost, "/api/v1/vault/secrets/{id}/bindings", deps.withAuth(http.HandlerFunc(handlers.CreateVaultSecretBinding)), &docs.Route{
		Summary: "Bind vault secret to consumer", OperationID: "createVaultSecretBinding", Tags: []string{"Vault"},
		Security: sec, Parameters: openapi3.Parameters{secretID},
		RequestBody: &docs.RequestBody{Required: true, Value: docs.GenericObject()},
		Responses: map[int]docs.Response{
			http.StatusCreated:      {Description: "Bound", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
			http.StatusNotFound:     {Description: "Not found", Value: docs.ErrorSchema()},
		},
	})
	s.registerRoute(http.MethodDelete, "/api/v1/vault/bindings/{id}", deps.withAuth(http.HandlerFunc(handlers.DeleteVaultSecretBinding)), &docs.Route{
		Summary: "Unbind vault secret", OperationID: "deleteVaultSecretBinding", Tags: []string{"Vault"},
		Security: sec, Parameters: openapi3.Parameters{bindingID},
		Responses: map[int]docs.Response{
			http.StatusNoContent:    {Description: "Unbound"},
			http.StatusUnauthorized: docs.AuthRequired(),
			http.StatusNotFound:     {Description: "Not found", Value: docs.ErrorSchema()},
		},
	})

	s.registerRoute(http.MethodGet, "/api/v1/vault/secrets/{id}/grants", deps.withAuth(http.HandlerFunc(handlers.ListVaultSecretGrants)), &docs.Route{
		Summary: "List vault secret grants", OperationID: "listVaultSecretGrants", Tags: []string{"Vault"},
		Security: sec, Parameters: openapi3.Parameters{secretID}, Responses: okList,
	})
	s.registerRoute(http.MethodPost, "/api/v1/vault/secrets/{id}/grants", deps.withAuth(http.HandlerFunc(handlers.CreateVaultSecretGrant)), &docs.Route{
		Summary: "Grant vault secret use", OperationID: "createVaultSecretGrant", Tags: []string{"Vault"},
		Security: sec, Parameters: openapi3.Parameters{secretID},
		RequestBody: &docs.RequestBody{Required: true, Value: docs.GenericObject()},
		Responses: map[int]docs.Response{
			http.StatusCreated:      {Description: "Granted", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
			http.StatusNotFound:     {Description: "Not found", Value: docs.ErrorSchema()},
		},
	})
}
