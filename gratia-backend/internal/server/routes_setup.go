package server

import (
	"net/http"

	"github.com/getkin/kin-openapi/openapi3"

	"gratia/internal/docs"
	"gratia/internal/handlers"
)

func (s *Server) registerSetupRoutes(deps routeDeps) {
	admin := deps.withPerm("settings.manage")
	s.registerRoute(http.MethodGet, "/api/v1/setup", admin(http.HandlerFunc(handlers.GetSetup)), &docs.Route{
		Summary:     "First-run wizard state",
		Description: "Whether setup is still required, the default password is unchanged, and this wizard has already accepted a base model.",
		OperationID: "getSetup",
		Tags:        []string{"Setup"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Wizard state", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
			http.StatusForbidden:    docs.AdminRequired(),
		},
	})
	s.registerRoute(http.MethodPost, "/api/v1/setup/base-model", admin(http.HandlerFunc(handlers.PostSetupBaseModel)), &docs.Route{
		Summary:     "Probe and bind the assistant base model",
		Description: "Saves the provider key, requires a non-embedding vision chat model with context >= 16384 and tool calling, probes it within 20s, assigns it to gratia-assistant, and closes first-run setup.",
		OperationID: "postSetupBaseModel",
		Tags:        []string{"Setup"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		RequestBody: &docs.RequestBody{Required: true, Value: docs.GenericObject()},
		Responses: map[int]docs.Response{
			http.StatusOK:                  {Description: "Model bound", Value: docs.GenericObject()},
			http.StatusUnprocessableEntity: {Description: "Capability bar failed", Value: docs.GenericObject()},
			http.StatusBadRequest:          docs.BadRequest(),
			http.StatusConflict:            {Description: "Password still default", Value: docs.GenericObject()},
			http.StatusUnauthorized:        docs.AuthRequired(),
			http.StatusForbidden:           docs.AdminRequired(),
		},
	})
	s.registerRoute(http.MethodPost, "/api/v1/setup/complete", admin(http.HandlerFunc(handlers.PostSetupComplete)), &docs.Route{
		Summary:     "Finish the first-run wizard",
		Description: "Stores the primary use and the accepted configuration plan.",
		OperationID: "postSetupComplete",
		Tags:        []string{"Setup"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		RequestBody: &docs.RequestBody{Required: true, Value: docs.GenericObject()},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Setup completed", Value: docs.GenericObject()},
			http.StatusBadRequest:   docs.BadRequest(),
			http.StatusConflict:     {Description: "Password or model still missing", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
			http.StatusForbidden:    docs.AdminRequired(),
		},
	})
}
