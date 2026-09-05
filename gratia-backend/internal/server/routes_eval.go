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

	s.registerRoute(http.MethodPost, "/api/v1/eval/suites/{id}/run", deps.withPerm("eval.manage")(http.HandlerFunc(handlers.StartEvalSuiteRun)), &docs.Route{
		Summary:     "Start eval suite run",
		Description: "Creates a pending eval run and enqueues EvalRunJob (agent target, ephemeral agentrun per case).",
		OperationID: "startEvalSuiteRun",
		Tags:        []string{"Evaluation"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{suiteID},
		Responses: map[int]docs.Response{
			http.StatusAccepted:     {Description: "Run accepted", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
			http.StatusForbidden:    docs.AdminRequired(),
		},
	})

	s.registerRoute(http.MethodPost, "/api/v1/eval/suites/{id}/prompt-improve", deps.withPerm("eval.manage")(http.HandlerFunc(handlers.StartEvalPromptImprove)), &docs.Route{
		Summary:     "Start prompt auto-improve job",
		Description: "Eval-driven system prompt research cycles. Does not mutate the agent; best_prompt is advisory. Optional max_cycles (1–8) and researcher_llm_id.",
		OperationID: "startEvalPromptImprove",
		Tags:        []string{"Evaluation"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{suiteID},
		RequestBody: &docs.RequestBody{Description: "max_cycles, researcher_llm_id", Required: false, Value: docs.GenericObject()},
		Responses: map[int]docs.Response{
			http.StatusAccepted:     {Description: "Improve job accepted", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
			http.StatusForbidden:    docs.AdminRequired(),
		},
	})

	improveID := docs.PathParam("id", "Prompt improve job UUID")

	s.registerRoute(http.MethodGet, "/api/v1/eval/prompt-improve", deps.withPerm("eval.read")(http.HandlerFunc(handlers.ListEvalPromptImproveJobs)), &docs.Route{
		Summary:     "List prompt-improve jobs",
		Description: "Optional filters: suite_id, status.",
		OperationID: "listEvalPromptImproveJobs",
		Tags:        []string{"Evaluation"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Job list", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
			http.StatusForbidden:    docs.AdminRequired(),
		},
	})

	s.registerRoute(http.MethodGet, "/api/v1/eval/prompt-improve/{id}", deps.withPerm("eval.read")(http.HandlerFunc(handlers.GetEvalPromptImproveJob)), &docs.Route{
		Summary:     "Get prompt-improve job",
		OperationID: "getEvalPromptImproveJob",
		Tags:        []string{"Evaluation"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{improveID},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Job detail", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
			http.StatusForbidden:    docs.AdminRequired(),
		},
	})

	s.registerRoute(http.MethodPost, "/api/v1/eval/prompt-improve/{id}/cancel", deps.withPerm("eval.manage")(http.HandlerFunc(handlers.CancelEvalPromptImproveJob)), &docs.Route{
		Summary:     "Cancel prompt-improve job",
		OperationID: "cancelEvalPromptImproveJob",
		Tags:        []string{"Evaluation"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{improveID},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Cancelled", Value: docs.GenericObject()},
			http.StatusConflict:     {Description: "Not cancellable"},
			http.StatusUnauthorized: docs.AuthRequired(),
			http.StatusForbidden:    docs.AdminRequired(),
		},
	})

	s.registerRoute(http.MethodPost, "/api/v1/eval/prompt-improve/{id}/accept", deps.withPerm("eval.manage")(http.HandlerFunc(handlers.AcceptEvalPromptImproveJob)), &docs.Route{
		Summary:     "Accept prompt-improve candidate",
		Description: "Applies best_prompt (or optional prompt / cycle_index) to the suite target. Respects eval hard gate against the candidate run; pass force=true to override (audited).",
		OperationID: "acceptEvalPromptImproveJob",
		Tags:        []string{"Evaluation"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{improveID},
		RequestBody: &docs.RequestBody{Description: "optional prompt, cycle_index, force", Required: false, Value: docs.GenericObject()},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Prompt applied", Value: docs.GenericObject()},
			http.StatusConflict:     {Description: "Not acceptable or eval_hard_gate"},
			http.StatusUnauthorized: docs.AuthRequired(),
			http.StatusForbidden:    docs.AdminRequired(),
		},
	})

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
