package server

import (
	"net/http"

	"github.com/getkin/kin-openapi/openapi3"

	"gratia/internal/docs"
	"gratia/internal/handlers"
)

// registerEvalRoutes wires Evaluation dataset APIs (Épica 0).
func (s *Server) registerEvalRoutes(deps routeDeps) {
	idParam := docs.PathParam("id", "Eval dataset UUID")
	vidParam := docs.PathParam("vid", "Eval dataset version UUID")

	s.registerRoute(http.MethodGet, "/api/v1/eval/datasets", deps.withPerm("eval.read")(http.HandlerFunc(handlers.ListEvalDatasets)), &docs.Route{
		Summary:     "List eval datasets",
		Description: "Admin evaluation datasets (versioned Q&A corpora).",
		OperationID: "listEvalDatasets",
		Tags:        []string{"Evaluation"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Dataset list", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
			http.StatusForbidden:    docs.AdminRequired(),
		},
	})

	s.registerRoute(http.MethodPost, "/api/v1/eval/datasets", deps.withPerm("eval.manage")(http.HandlerFunc(handlers.CreateEvalDataset)), &docs.Route{
		Summary:     "Create eval dataset",
		Description: "Creates an empty logical dataset; publish versions via POST .../versions.",
		OperationID: "createEvalDataset",
		Tags:        []string{"Evaluation"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		RequestBody: &docs.RequestBody{Description: "name + description", Required: true, Value: docs.GenericObject()},
		Responses: map[int]docs.Response{
			http.StatusCreated:      {Description: "Created", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
			http.StatusForbidden:    docs.AdminRequired(),
		},
	})

	s.registerRoute(http.MethodGet, "/api/v1/eval/datasets/{id}", deps.withPerm("eval.read")(http.HandlerFunc(handlers.GetEvalDataset)), &docs.Route{
		Summary:     "Get eval dataset",
		Description: "Dataset metadata plus published versions.",
		OperationID: "getEvalDataset",
		Tags:        []string{"Evaluation"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{idParam},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Dataset + versions", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
			http.StatusForbidden:    docs.AdminRequired(),
		},
	})

	s.registerRoute(http.MethodPatch, "/api/v1/eval/datasets/{id}", deps.withPerm("eval.manage")(http.HandlerFunc(handlers.UpdateEvalDataset)), &docs.Route{
		Summary:     "Update eval dataset metadata",
		OperationID: "updateEvalDataset",
		Tags:        []string{"Evaluation"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{idParam},
		RequestBody: &docs.RequestBody{Description: "Partial name/description", Required: true, Value: docs.GenericObject()},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Updated", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
			http.StatusForbidden:    docs.AdminRequired(),
		},
	})

	s.registerRoute(http.MethodDelete, "/api/v1/eval/datasets/{id}", deps.withPerm("eval.manage")(http.HandlerFunc(handlers.DeleteEvalDataset)), &docs.Route{
		Summary:     "Delete eval dataset",
		Description: "Cascades versions and rows.",
		OperationID: "deleteEvalDataset",
		Tags:        []string{"Evaluation"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{idParam},
		Responses: map[int]docs.Response{
			http.StatusNoContent:    {Description: "Deleted"},
			http.StatusUnauthorized: docs.AuthRequired(),
			http.StatusForbidden:    docs.AdminRequired(),
		},
	})

	s.registerRoute(http.MethodPost, "/api/v1/eval/datasets/{id}/versions", deps.withPerm("eval.manage")(http.HandlerFunc(handlers.PublishEvalDatasetVersion)), &docs.Route{
		Summary:     "Publish eval dataset version",
		Description: "Import JSON/JSONL/CSV cases into an immutable version (max 5000 rows).",
		OperationID: "publishEvalDatasetVersion",
		Tags:        []string{"Evaluation"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{idParam},
		RequestBody: &docs.RequestBody{Description: "JSON {rows} or JSONL/CSV body/multipart file", Required: true, Value: docs.GenericObject()},
		Responses: map[int]docs.Response{
			http.StatusCreated:      {Description: "Version published", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
			http.StatusForbidden:    docs.AdminRequired(),
		},
	})

	s.registerRoute(http.MethodGet, "/api/v1/eval/datasets/{id}/versions/{vid}/rows", deps.withPerm("eval.read")(http.HandlerFunc(handlers.ListEvalDatasetRows)), &docs.Route{
		Summary:     "List eval dataset rows",
		Description: "Paginated immutable cases for a published version.",
		OperationID: "listEvalDatasetRows",
		Tags:        []string{"Evaluation"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{idParam, vidParam},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Rows page", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
			http.StatusForbidden:    docs.AdminRequired(),
		},
	})

	suiteID := docs.PathParam("id", "Eval suite UUID")
	agentID := docs.PathParam("agentID", "Agent UUID")

	s.registerRoute(http.MethodGet, "/api/v1/eval/suites", deps.withPerm("eval.read")(http.HandlerFunc(handlers.ListEvalSuites)), &docs.Route{
		Summary:     "List eval suites",
		OperationID: "listEvalSuites",
		Tags:        []string{"Evaluation"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Suite list", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
			http.StatusForbidden:    docs.AdminRequired(),
		},
	})

	s.registerRoute(http.MethodPost, "/api/v1/eval/suites", deps.withPerm("eval.manage")(http.HandlerFunc(handlers.CreateEvalSuite)), &docs.Route{
		Summary:     "Create eval suite",
		Description: "Agent or LLM target + dataset pin + judges/budgets/thresholds.",
		OperationID: "createEvalSuite",
		Tags:        []string{"Evaluation"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		RequestBody: &docs.RequestBody{Description: "Suite config", Required: true, Value: docs.GenericObject()},
		Responses: map[int]docs.Response{
			http.StatusCreated:      {Description: "Created", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
			http.StatusForbidden:    docs.AdminRequired(),
		},
	})

	s.registerRoute(http.MethodGet, "/api/v1/eval/suites/{id}", deps.withPerm("eval.read")(http.HandlerFunc(handlers.GetEvalSuite)), &docs.Route{
		Summary:     "Get eval suite",
		OperationID: "getEvalSuite",
		Tags:        []string{"Evaluation"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{suiteID},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Suite", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
			http.StatusForbidden:    docs.AdminRequired(),
		},
	})

	s.registerRoute(http.MethodPatch, "/api/v1/eval/suites/{id}", deps.withPerm("eval.manage")(http.HandlerFunc(handlers.UpdateEvalSuite)), &docs.Route{
		Summary:     "Update eval suite",
		OperationID: "updateEvalSuite",
		Tags:        []string{"Evaluation"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{suiteID},
		RequestBody: &docs.RequestBody{Description: "Suite config", Required: true, Value: docs.GenericObject()},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Updated", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
			http.StatusForbidden:    docs.AdminRequired(),
		},
	})

	s.registerRoute(http.MethodDelete, "/api/v1/eval/suites/{id}", deps.withPerm("eval.manage")(http.HandlerFunc(handlers.DeleteEvalSuite)), &docs.Route{
		Summary:     "Delete eval suite",
		OperationID: "deleteEvalSuite",
		Tags:        []string{"Evaluation"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{suiteID},
		Responses: map[int]docs.Response{
			http.StatusNoContent:    {Description: "Deleted"},
			http.StatusUnauthorized: docs.AuthRequired(),
			http.StatusForbidden:    docs.AdminRequired(),
		},
	})

	s.registerRoute(http.MethodPut, "/api/v1/eval/suites/{id}/agents/{agentID}", deps.withPerm("eval.manage")(http.HandlerFunc(handlers.LinkAgentEvalSuite)), &docs.Route{
		Summary:     "Link agent to eval suite",
		Description: "Sets agents.eval_suite_id for soft regression gating.",
		OperationID: "linkAgentEvalSuite",
		Tags:        []string{"Evaluation"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{suiteID, agentID},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Linked", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
			http.StatusForbidden:    docs.AdminRequired(),
		},
	})

	s.registerRoute(http.MethodDelete, "/api/v1/eval/suites/{id}/agents/{agentID}", deps.withPerm("eval.manage")(http.HandlerFunc(handlers.UnlinkAgentEvalSuite)), &docs.Route{
		Summary:     "Unlink agent from eval suite",
		OperationID: "unlinkAgentEvalSuite",
		Tags:        []string{"Evaluation"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{suiteID, agentID},
		Responses: map[int]docs.Response{
			http.StatusNoContent:    {Description: "Unlinked"},
			http.StatusUnauthorized: docs.AuthRequired(),
			http.StatusForbidden:    docs.AdminRequired(),
		},
	})
}
