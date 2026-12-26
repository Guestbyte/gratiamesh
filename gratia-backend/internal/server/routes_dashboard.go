package server

import (
	"net/http"

	"github.com/getkin/kin-openapi/openapi3"

	"gratia/internal/docs"
	"gratia/internal/handlers"
)

// registerDashboardRoutes wires the admin dashboard widgets, the footer
// status pulse, and the in-app /api/v1/metrics/* endpoints. The
// Prometheus /metrics endpoint stays in routes_system.go.
func (s *Server) registerDashboardRoutes(deps routeDeps) {
	s.registerRoute(http.MethodGet, "/api/v1/dashboard/stats", deps.withPerm("metrics.view")(http.HandlerFunc(handlers.DashboardStats)), &docs.Route{
		Summary:     "KPIs del dashboard",
		Description: "Estad?sticas agregadas de la plataforma.",
		OperationID: "getDashboardStats",
		Tags:        []string{"Dashboard"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Estad?sticas", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})
	s.registerRoute(http.MethodGet, "/api/v1/dashboard/activity", deps.withPerm("metrics.view")(http.HandlerFunc(handlers.DashboardActivity)), nil)
	s.registerRoute(http.MethodGet, "/api/v1/dashboard/activity/{id}", deps.withPerm("metrics.view")(http.HandlerFunc(handlers.DashboardActivityDetail)), nil)
	s.registerRoute(http.MethodGet, "/api/v1/dashboard/health", deps.withPerm("metrics.view")(http.HandlerFunc(handlers.DashboardHealth)), nil)
	s.registerRoute(http.MethodGet, "/api/v1/footer/status", deps.withPerm("ui.admin_access")(http.HandlerFunc(handlers.FooterStatus)), nil)

	s.registerRoute(http.MethodGet, "/api/v1/metrics/chat", deps.withPerm("metrics.view")(http.HandlerFunc(handlers.ChatMetrics)), nil)
	s.registerRoute(http.MethodGet, "/api/v1/metrics/overview", deps.withPerm("metrics.view")(http.HandlerFunc(handlers.MetricsOverview)), nil)
	s.registerRoute(http.MethodGet, "/api/v1/metrics/costs", deps.withPerm("metrics.view")(http.HandlerFunc(handlers.CostMetrics)), nil)
	s.registerRoute(http.MethodGet, "/api/v1/token-quotas/status", deps.withPerm("ui.admin_access")(http.HandlerFunc(handlers.GetTokenQuotaStatus)), &docs.Route{
		Summary:     "Estado de cuotas de tokens",
		Description: "Porcentaje de consumo del periodo actual para user/agent/llm.",
		OperationID: "getTokenQuotaStatus",
		Tags:        []string{"FinOps"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "statuses", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})
}
