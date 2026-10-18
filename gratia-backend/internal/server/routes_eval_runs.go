package server

import (
	"net/http"

	"github.com/getkin/kin-openapi/openapi3"

	"gratia/internal/docs"
	"gratia/internal/handlers"
)

// registerEvalRunRoutes wires eval run + results + compare APIs.
func (s *Server) registerEvalRunRoutes(deps routeDeps) {

	suiteID := docs.PathParam("id", "Eval suite UUID")
	runID := docs.PathParam("id", "Eval run UUID")

	s.registerRoute(http.MethodGet, "/api/v1/eval/runs", deps.withPerm("eval.read")(http.HandlerFunc(handlers.ListEvalRuns)), &docs.Route{
		Summary:     "List eval runs",
		Description: "Optional filters: suite_id, status.",
		OperationID: "listEvalRuns",
		Tags:        []string{"Evaluation"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Run list", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
			http.StatusForbidden:    docs.AdminRequired(),
		},
	})

	s.registerRoute(http.MethodGet, "/api/v1/eval/runs/{id}", deps.withPerm("eval.read")(http.HandlerFunc(handlers.GetEvalRun)), &docs.Route{
		Summary:     "Get eval run",
		OperationID: "getEvalRun",
		Tags:        []string{"Evaluation"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{runID},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Run", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
			http.StatusForbidden:    docs.AdminRequired(),
		},
	})

	s.registerRoute(http.MethodGet, "/api/v1/eval/runs/{id}/progress", deps.withPerm("eval.read")(http.HandlerFunc(handlers.GetEvalRunProgress)), &docs.Route{
		Summary:     "Get eval run progress",
		Description: "Live progress: results_count, passed/failed vs dataset_row_count while run is pending or running.",
		OperationID: "getEvalRunProgress",
		Tags:        []string{"Evaluation"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{runID},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Run progress", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
			http.StatusForbidden:    docs.AdminRequired(),
		},
	})

	s.registerRoute(http.MethodPost, "/api/v1/eval/runs/{id}/cancel", deps.withPerm("eval.manage")(http.HandlerFunc(handlers.CancelEvalRun)), &docs.Route{
		Summary:     "Cancel eval run",
		Description: "Cancels a pending or running eval run. Worker stops between cases; partial results remain visible.",
		OperationID: "cancelEvalRun",
		Tags:        []string{"Evaluation"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{runID},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Run cancelled", Value: docs.GenericObject()},
			http.StatusConflict:     {Description: "Run not cancellable"},
			http.StatusUnauthorized: docs.AuthRequired(),
			http.StatusForbidden:    docs.AdminRequired(),
		},
	})

	s.registerRoute(http.MethodGet, "/api/v1/eval/runs/{id}/results", deps.withPerm("eval.read")(http.HandlerFunc(handlers.ListEvalRunResults)), &docs.Route{
		Summary:     "List eval run results",
		OperationID: "listEvalRunResults",
		Tags:        []string{"Evaluation"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{runID},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Per-case results", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
			http.StatusForbidden:    docs.AdminRequired(),
		},
	})

	s.registerRoute(http.MethodGet, "/api/v1/eval/runs/{id}/report.pdf", deps.withPerm("eval.read")(http.HandlerFunc(handlers.ExportEvalRunReportPDF)), &docs.Route{
		Summary:     "Download eval run PDF report",
		Description: "Exports a single-page PDF summary (status, pass rate, comparison, sample cases).",
		OperationID: "exportEvalRunReportPDF",
		Tags:        []string{"Evaluation"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{runID},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "application/pdf"},
			http.StatusUnauthorized: docs.AuthRequired(),
			http.StatusForbidden:    docs.AdminRequired(),
			http.StatusNotFound:     {Description: "Run not found"},
		},
	})

	s.registerRoute(http.MethodGet, "/api/v1/eval/prompt-accept-history", deps.withPerm("eval.read")(http.HandlerFunc(handlers.ListEvalPromptAcceptHistory)), &docs.Route{
		Summary:     "List prompt accept history",
		Description: "Audit trail of prompts promoted via prompt-improve Accept. Filter by suite_id, agent_id, or improve_job_id.",
		OperationID: "listEvalPromptAcceptHistory",
		Tags:        []string{"Evaluation"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "History page", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
			http.StatusForbidden:    docs.AdminRequired(),
		},
	})

	s.registerRoute(http.MethodPost, "/api/v1/eval/runs/{id}/compare", deps.withPerm("eval.manage")(http.HandlerFunc(handlers.CompareEvalRun)), &docs.Route{
		Summary:     "Compare eval run to baseline",
		Description: "Recomputes comparison against an explicit baseline run (same suite + dataset version).",
		OperationID: "compareEvalRun",
		Tags:        []string{"Evaluation"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{runID},
		RequestBody: &docs.RequestBody{Description: "baseline_run_id", Required: true, Value: docs.GenericObject()},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Updated run with comparison", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
			http.StatusForbidden:    docs.AdminRequired(),
		},
	})

	s.registerRoute(http.MethodPost, "/api/v1/eval/suites/{id}/schedule", deps.withPerm("eval.manage")(http.HandlerFunc(handlers.ScheduleEvalSuite)), &docs.Route{
		Summary:     "Enable or disable eval suite schedule",
		Description: "Sets schedule_enabled + schedule_cron preset (1d|2d|3d|7d|14d|30d) and next_run_at.",
		OperationID: "scheduleEvalSuite",
		Tags:        []string{"Evaluation"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{suiteID},
		RequestBody: &docs.RequestBody{Description: "enabled + schedule_cron", Required: true, Value: docs.GenericObject()},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Suite schedule updated", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
			http.StatusForbidden:    docs.AdminRequired(),
		},
	})
}
