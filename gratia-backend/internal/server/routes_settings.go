package server

import (
	"net/http"

	"github.com/getkin/kin-openapi/openapi3"

	"gratia/internal/docs"
	"gratia/internal/handlers"
)

// registerSettingsRoutes wires the admin-only app-settings endpoints,
// including branding avatar management. The public /api/v1/branding and
// /api/v1/branding/avatar live in routes_system.go.
func (s *Server) registerSettingsRoutes(deps routeDeps) {
	s.registerRoute(http.MethodGet, "/api/v1/app-settings/model-prices", deps.withPerm("settings.read")(http.HandlerFunc(handlers.GetModelPrices)), &docs.Route{
		Summary: "Read model price table", Description: "Administrator-maintained USD per million token rates; no provider synchronization is performed.",
		OperationID: "getModelPrices", Tags: []string{"Settings"}, Security: []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{http.StatusOK: {Description: "Configured exact model-name price map", Value: docs.GenericObject()}, http.StatusForbidden: docs.AdminRequired()},
	})
	s.registerRoute(http.MethodPut, "/api/v1/app-settings/model-prices", deps.withPerm("settings.manage")(http.HandlerFunc(handlers.PutModelPrices)), &docs.Route{
		Summary: "Replace model price table", Description: "Rates are USD per million tokens and must be supplied/updated explicitly by an administrator.",
		OperationID: "putModelPrices", Tags: []string{"Settings"}, Security: []openapi3.SecurityRequirement{docs.BearerRequirement()},
		RequestBody: &docs.RequestBody{Description: "Map from exact llms.model_name values to input/output USD per million tokens", Required: true, Value: docs.GenericObject()},
		Responses:   map[int]docs.Response{http.StatusOK: {Description: "Updated price table", Value: docs.GenericObject()}, http.StatusBadRequest: docs.BadRequest(), http.StatusForbidden: docs.AdminRequired()},
	})
	s.registerRoute(http.MethodGet, "/api/v1/app-settings", deps.withPerm("settings.read")(http.HandlerFunc(handlers.GetAppSettings)), &docs.Route{
		Summary:     "Configuraci?n de aplicaci?n",
		Description: "Ajustes globales (solo admin).",
		OperationID: "getAppSettings",
		Tags:        []string{"Settings"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Settings", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
			http.StatusForbidden:    docs.AdminRequired(),
		},
	})

	s.registerRoute(http.MethodPost, "/api/v1/app-settings/hnsw-rebuild", deps.withPerm("settings.manage")(http.HandlerFunc(handlers.PostRebuildHNSW)), &docs.Route{
		Summary:     "Reconstruir índice HNSW",
		Description: "Encola un job que crea los índices parciales de chunk_embeddings con m y ef_construction de Settings.",
		OperationID: "rebuildHnswIndex",
		Tags:        []string{"Settings"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{
			http.StatusAccepted:     {Description: "Job encolado", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
			http.StatusForbidden:    docs.AdminRequired(),
		},
	})

	s.registerRoute(http.MethodPatch, "/api/v1/app-settings", deps.withPerm("settings.manage")(http.HandlerFunc(handlers.PatchAppSettings)), &docs.Route{
		Summary:     "Actualizar configuraci?n",
		Description: "Parcial: nombre, log level, concurrencia, chunks, rate limit (solo admin).",
		OperationID: "patchAppSettings",
		Tags:        []string{"Settings"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		RequestBody: &docs.RequestBody{Description: "Campos a actualizar", Required: true, Value: docs.GenericObject()},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Settings actualizados", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
			http.StatusForbidden:    docs.AdminRequired(),
		},
	})

	s.registerRoute(http.MethodGet, "/api/v1/admin/runtime-config", deps.withPerm("settings.read")(http.HandlerFunc(handlers.GetRuntimeConfig)), &docs.Route{
		Summary: "Global agent execution switch", OperationID: "getRuntimeConfig", Tags: []string{"Settings"},
		Security:  []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{http.StatusOK: {Description: "Runtime config", Value: docs.GenericObject()}, http.StatusForbidden: docs.AdminRequired()},
	})
	s.registerRoute(http.MethodPatch, "/api/v1/admin/runtime-config", deps.withPerm("settings.manage")(http.HandlerFunc(handlers.PatchRuntimeConfig)), &docs.Route{
		Summary: "Update global agent execution switch", OperationID: "patchRuntimeConfig", Tags: []string{"Settings"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		RequestBody: &docs.RequestBody{Description: "enabled boolean", Required: true, Value: docs.GenericObject()},
		Responses:   map[int]docs.Response{http.StatusOK: {Description: "Updated runtime config", Value: docs.GenericObject()}, http.StatusBadRequest: {Description: "Invalid config", Value: docs.GenericObject()}, http.StatusForbidden: docs.AdminRequired()},
	})
	s.registerRoute(http.MethodGet, "/api/v1/admin/bifrost-breaker", deps.withPerm("settings.read")(http.HandlerFunc(handlers.GetBifrostBreakerConfig)), &docs.Route{
		Summary: "Bifrost circuit breaker configuration", OperationID: "getBifrostBreakerConfig", Tags: []string{"Settings"},
		Security:  []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{http.StatusOK: {Description: "Breaker config", Value: docs.GenericObject()}, http.StatusForbidden: docs.AdminRequired()},
	})
	s.registerRoute(http.MethodPatch, "/api/v1/admin/bifrost-breaker", deps.withPerm("settings.manage")(http.HandlerFunc(handlers.PatchBifrostBreakerConfig)), &docs.Route{
		Summary: "Update Bifrost circuit breaker configuration", OperationID: "patchBifrostBreakerConfig", Tags: []string{"Settings"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		RequestBody: &docs.RequestBody{Description: "enabled, failure_threshold, open_timeout_seconds", Required: true, Value: docs.GenericObject()},
		Responses:   map[int]docs.Response{http.StatusOK: {Description: "Updated breaker config", Value: docs.GenericObject()}, http.StatusBadRequest: {Description: "Invalid config", Value: docs.GenericObject()}, http.StatusForbidden: docs.AdminRequired()},
	})

	s.registerRoute(http.MethodPost, "/api/v1/app-settings/branding/avatar", deps.withPerm("settings.manage")(http.HandlerFunc(handlers.PostBrandingAvatar)), &docs.Route{
		Summary:     "Subir avatar de sistema",
		Description: "PNG/JPEG/GIF/WebP, m?x. 2 MB (solo admin).",
		OperationID: "postBrandingAvatar",
		Tags:        []string{"Settings"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Settings con avatar", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
			http.StatusForbidden:    docs.AdminRequired(),
		},
	})

	s.registerRoute(http.MethodPost, "/api/v1/app-settings/branding/favicon", deps.withPerm("settings.manage")(http.HandlerFunc(handlers.PostBrandingFavicon)), &docs.Route{
		Summary:     "Subir favicon de sistema",
		Description: "PNG/JPEG/GIF/WebP, máx. 2 MB (solo admin).",
		OperationID: "postBrandingFavicon",
		Tags:        []string{"Settings"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Settings con favicon", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
			http.StatusForbidden:    docs.AdminRequired(),
		},
	})

	s.registerRoute(http.MethodDelete, "/api/v1/app-settings/branding/favicon", deps.withPerm("settings.manage")(http.HandlerFunc(handlers.DeleteBrandingFavicon)), &docs.Route{
		Summary:     "Eliminar favicon de sistema",
		OperationID: "deleteBrandingFavicon",
		Tags:        []string{"Settings"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Favicon eliminado", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
			http.StatusForbidden:    docs.AdminRequired(),
		},
	})

	s.registerRoute(http.MethodDelete, "/api/v1/app-settings/branding/avatar", deps.withPerm("settings.manage")(http.HandlerFunc(handlers.DeleteBrandingAvatar)), &docs.Route{
		Summary:     "Eliminar avatar de sistema",
		OperationID: "deleteBrandingAvatar",
		Tags:        []string{"Settings"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Avatar eliminado", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
			http.StatusForbidden:    docs.AdminRequired(),
		},
	})

	// Fase 1 (extraction): advertise per-mode capabilities + Tika reachability.
	s.registerRoute(http.MethodGet, "/api/v1/app-settings/extraction-capabilities", deps.withPerm("settings.read")(http.HandlerFunc(handlers.GetExtractionCapabilities)), &docs.Route{
		Summary:     "Capacidades de extracción",
		Description: "Modo global, max_bytes, alcanzabilidad de Tika y tipos MIME soportados por modo.",
		OperationID: "getExtractionCapabilities",
		Tags:        []string{"Settings"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Capacidades de extracción", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
			http.StatusForbidden:    docs.AdminRequired(),
		},
	})

	s.registerRoute(http.MethodGet, "/api/v1/alerts/status", deps.withPerm("settings.read")(http.HandlerFunc(handlers.GetAlertsStatus)), &docs.Route{
		Summary:     "Alert channel status",
		Description: "SMTP configured flag and firing counts (24h).",
		OperationID: "getAlertsStatus",
		Tags:        []string{"Alerts"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Status", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
			http.StatusForbidden:    docs.AdminRequired(),
		},
	})
	s.registerRoute(http.MethodGet, "/api/v1/alerts/rules", deps.withPerm("settings.read")(http.HandlerFunc(handlers.GetAlertsRules)), &docs.Route{
		Summary:     "Alert rules catalog",
		Description: "Fixed system alert rules with current config + defaults (read-only; edit via PATCH /app-settings alert_rules).",
		OperationID: "getAlertsRules",
		Tags:        []string{"Alerts"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Rules", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
			http.StatusForbidden:    docs.AdminRequired(),
		},
	})
	s.registerRoute(http.MethodGet, "/api/v1/alerts/firings", deps.withPerm("settings.read")(http.HandlerFunc(handlers.ListAlertFirings)), &docs.Route{
		Summary:     "List alert firings",
		OperationID: "listAlertFirings",
		Tags:        []string{"Alerts"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Firings", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
			http.StatusForbidden:    docs.AdminRequired(),
		},
	})
	s.registerRoute(http.MethodPost, "/api/v1/alerts/firings/bulk/delete", deps.withPerm("settings.manage")(http.HandlerFunc(handlers.BulkDeleteAlertFirings)), &docs.Route{
		Summary:     "Bulk delete alert firings",
		Description: "Delete up to 200 firings by id (inbox cleanup).",
		OperationID: "bulkDeleteAlertFirings",
		Tags:        []string{"Alerts"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		RequestBody: &docs.RequestBody{Description: "ids[]", Required: true, Value: docs.GenericObject()},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Deleted count", Value: docs.GenericObject()},
			http.StatusBadRequest:   {Description: "Invalid body", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
			http.StatusForbidden:    docs.AdminRequired(),
		},
	})
	s.registerRoute(http.MethodGet, "/api/v1/alerts/firings/{id}", deps.withPerm("settings.read")(http.HandlerFunc(handlers.GetAlertFiring)), &docs.Route{
		Summary:     "Get alert firing",
		OperationID: "getAlertFiring",
		Tags:        []string{"Alerts"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Firing", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
			http.StatusForbidden:    docs.AdminRequired(),
		},
	})
	s.registerRoute(http.MethodGet, "/api/v1/alerts/resources/{resourceType}/{resourceId}/firings", deps.withPerm("settings.read")(http.HandlerFunc(handlers.ListAlertFiringsForResource)), &docs.Route{
		Summary:     "List firings for resource",
		OperationID: "listAlertFiringsForResource",
		Tags:        []string{"Alerts"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Firings", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
			http.StatusForbidden:    docs.AdminRequired(),
		},
	})
	s.registerRoute(http.MethodGet, "/api/v1/admin/observability/grafana", deps.withPerm("settings.manage")(http.HandlerFunc(handlers.GetGrafanaObservability)), &docs.Route{
		Summary:     "Grafana admin access (bundled observability)",
		Description: "Returns public URL and admin credentials from Helm Secret when observability is enabled. Password source: observability.grafana.adminPassword.",
		OperationID: "getGrafanaObservability",
		Tags:        []string{"Settings"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Grafana access info", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
			http.StatusForbidden:    docs.AdminRequired(),
		},
	})

	s.registerRoute(http.MethodPost, "/api/v1/alerts/channel/test", deps.withPerm("settings.manage")(http.HandlerFunc(handlers.PostAlertChannelTest)), &docs.Route{
		Summary:     "Test SMTP alert channel",
		OperationID: "testAlertChannel",
		Tags:        []string{"Alerts"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		RequestBody: &docs.RequestBody{Description: "Optional to email", Required: false, Value: docs.GenericObject()},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Sent", Value: docs.GenericObject()},
			http.StatusBadRequest:   {Description: "SMTP error", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
			http.StatusForbidden:    docs.AdminRequired(),
		},
	})
}
