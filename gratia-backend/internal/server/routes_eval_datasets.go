package server

import (
	"net/http"

	"github.com/getkin/kin-openapi/openapi3"

	"gratia/internal/docs"
	"gratia/internal/handlers"
)

// registerEvalDatasetRoutes wires judge catalog + dataset/version APIs.
func (s *Server) registerEvalDatasetRoutes(deps routeDeps) {
	idParam := docs.PathParam("id", "Eval dataset UUID")
	vidParam := docs.PathParam("vid", "Eval dataset version UUID")

	s.registerRoute(http.MethodGet, "/api/v1/eval/judges", deps.withPerm("eval.read")(http.HandlerFunc(handlers.ListEvalJudges)), &docs.Route{
		Summary:     "List eval judge catalog",
		Description: "Built-in judge kinds including llm_custom with config.system_prompt.",
		OperationID: "listEvalJudges",
		Tags:        []string{"Evaluation"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Judge catalog", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
			http.StatusForbidden:    docs.AdminRequired(),
		},
	})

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

	s.registerRoute(http.MethodGet, "/api/v1/eval/datasets/template", deps.withPerm("eval.read")(http.HandlerFunc(handlers.DownloadEvalDatasetTemplate)), &docs.Route{
		Summary:     "Download eval dataset import template",
		Description: "Canonical CSV or JSONL template with query, expected_answer, expected_behavior columns.",
		OperationID: "downloadEvalDatasetTemplate",
		Tags:        []string{"Evaluation"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Template file"},
			http.StatusBadRequest:   {Description: "Invalid format", Value: docs.ErrorSchema()},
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

	s.registerRoute(http.MethodGet, "/api/v1/eval/datasets/{id}/versions/{vid}/export", deps.withPerm("eval.read")(http.HandlerFunc(handlers.ExportEvalDatasetVersion)), &docs.Route{
		Summary:     "Export eval dataset version",
		Description: "Download all cases for a published version as CSV or JSONL (format=csv|jsonl).",
		OperationID: "exportEvalDatasetVersion",
		Tags:        []string{"Evaluation"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{idParam, vidParam},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "CSV or JSONL file"},
			http.StatusBadRequest:   {Description: "Invalid format", Value: docs.ErrorSchema()},
			http.StatusUnauthorized: docs.AuthRequired(),
			http.StatusForbidden:    docs.AdminRequired(),
		},
	})

	s.registerRoute(http.MethodGet, "/api/v1/eval/case-preview", deps.withPerm("eval.manage")(http.HandlerFunc(handlers.PreviewEvalCase)), &docs.Route{
		Summary:     "Preview candidate eval case",
		Description: "Load a failed eval result or thumbs-down feedback turn on demand for admin review before adding to a dataset.",
		OperationID: "previewEvalCase",
		Tags:        []string{"Evaluation"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Candidate case preview", Value: docs.GenericObject()},
			http.StatusGone:         {Description: "Source message deleted by retention", Value: docs.ErrorSchema()},
			http.StatusUnauthorized: docs.AuthRequired(),
			http.StatusForbidden:    docs.AdminRequired(),
		},
	})

	s.registerRoute(http.MethodPost, "/api/v1/eval/datasets/{id}/cases", deps.withPerm("eval.manage")(http.HandlerFunc(handlers.AddEvalDatasetCase)), &docs.Route{
		Summary:     "Add reviewed case to eval dataset",
		Description: "Publish a new immutable version (stage=traces) appending one reviewed case to the latest version.",
		OperationID: "addEvalDatasetCase",
		Tags:        []string{"Evaluation"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{idParam},
		RequestBody: &docs.RequestBody{Description: "Reviewed case payload", Required: true, Value: docs.GenericObject()},
		Responses: map[int]docs.Response{
			http.StatusCreated:      {Description: "New version published", Value: docs.GenericObject()},
			http.StatusConflict:     {Description: "Version conflict or duplicate query", Value: docs.ErrorSchema()},
			http.StatusUnauthorized: docs.AuthRequired(),
			http.StatusForbidden:    docs.AdminRequired(),
		},
	})
}
