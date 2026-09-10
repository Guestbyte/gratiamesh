package server

import (
	"net/http"

	"github.com/getkin/kin-openapi/openapi3"

	"gratia/internal/docs"
	"gratia/internal/handlers"
)

// registerEvalSuiteRoutes wires eval suite + prompt-improve APIs.
func (s *Server) registerEvalSuiteRoutes(deps routeDeps) {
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
}
