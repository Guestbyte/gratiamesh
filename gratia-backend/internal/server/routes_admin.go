package server

import (
	"net/http"

	"github.com/getkin/kin-openapi/openapi3"

	"gratia/internal/docs"
	"gratia/internal/handlers"
)

// registerAdminRoutes wires background job queue admin endpoints under /api/v1/admin.
func (s *Server) registerAdminRoutes(deps routeDeps) {
	jobIDParam := docs.PathParam("id", "Identificador numérico del background job")

	s.registerRoute(http.MethodGet, "/api/v1/admin/background-jobs/kinds", deps.withPerm("jobs.read")(http.HandlerFunc(handlers.ListBackgroundJobKindsAdmin)), &docs.Route{
		Summary:     "Políticas por tipo de job",
		Description: "Lista kinds conocidos con flag paused y conteos en cola.",
		OperationID: "listBackgroundJobKinds",
		Tags:        []string{"Admin"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Lista de kinds", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})

	kindParam := docs.PathParam("kind", "Nombre del job kind (ej. ReconcileBifrostJob)")

	s.registerRoute(http.MethodPatch, "/api/v1/admin/background-jobs/kinds/{kind}", deps.withPerm("jobs.manage")(http.HandlerFunc(handlers.PatchBackgroundJobKindAdmin)), &docs.Route{
		Summary:     "Pausar o reanudar un tipo de job",
		Description: "Cuando paused=true, el runner no reclama jobs de ese kind y los schedulers no encolan nuevos.",
		OperationID: "patchBackgroundJobKind",
		Tags:        []string{"Admin"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{kindParam},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Política actualizada", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})

	s.registerRoute(http.MethodGet, "/api/v1/admin/background-jobs/summary", deps.withPerm("jobs.read")(http.HandlerFunc(handlers.BackgroundJobsSummary)), &docs.Route{
		Summary:     "Resumen cola background jobs",
		Description: "Conteos por estado (pending, running, failed, completed).",
		OperationID: "backgroundJobsSummary",
		Tags:        []string{"Admin"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Resumen", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})

	s.registerRoute(http.MethodGet, "/api/v1/admin/background-jobs", deps.withPerm("jobs.read")(http.HandlerFunc(handlers.ListBackgroundJobsAdmin)), &docs.Route{
		Summary:     "Listar background jobs",
		Description: "Lista jobs de gratia.background_jobs con filtros status, kind y búsqueda.",
		OperationID: "listBackgroundJobs",
		Tags:        []string{"Admin"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Colección de jobs", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})

	s.registerRoute(http.MethodPost, "/api/v1/admin/background-jobs/bulk/retry", deps.withPerm("jobs.manage")(http.HandlerFunc(handlers.BulkRetryBackgroundJobsAdmin)), &docs.Route{
		Summary:     "Reencolar background jobs (bulk)",
		Description: "Resetea a pending los jobs indicados (failed, completed o running).",
		OperationID: "bulkRetryBackgroundJobs",
		Tags:        []string{"Admin"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Resultado bulk", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})

	s.registerRoute(http.MethodPost, "/api/v1/admin/background-jobs/bulk/cancel", deps.withPerm("jobs.manage")(http.HandlerFunc(handlers.BulkCancelBackgroundJobsAdmin)), &docs.Route{
		Summary:     "Cancelar background jobs (bulk)",
		Description: "Marca como failed los jobs pending/running indicados.",
		OperationID: "bulkCancelBackgroundJobs",
		Tags:        []string{"Admin"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Resultado bulk", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})

	s.registerRoute(http.MethodPost, "/api/v1/admin/background-jobs/bulk/cancel-filter", deps.withPerm("jobs.manage")(http.HandlerFunc(handlers.CancelBackgroundJobsByFilterAdmin)), &docs.Route{
		Summary:     "Cancelar jobs por filtro",
		Description: "Cancela todos los pending/running que coincidan con status, kind y búsqueda (como el listado admin).",
		OperationID: "cancelBackgroundJobsByFilter",
		Tags:        []string{"Admin"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Número cancelados", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})

	s.registerRoute(http.MethodPost, "/api/v1/admin/background-jobs/bulk/delete", deps.withPerm("jobs.manage")(http.HandlerFunc(handlers.BulkDeleteBackgroundJobsAdmin)), &docs.Route{
		Summary:     "Eliminar background jobs (bulk)",
		Description: "Borra permanentemente jobs failed o completed indicados por id.",
		OperationID: "bulkDeleteBackgroundJobs",
		Tags:        []string{"Admin"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Resultado bulk", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})

	s.registerRoute(http.MethodPost, "/api/v1/admin/background-jobs/bulk/delete-filter", deps.withPerm("jobs.manage")(http.HandlerFunc(handlers.DeleteBackgroundJobsByFilterAdmin)), &docs.Route{
		Summary:     "Eliminar jobs por filtro",
		Description: "Borra todos los failed/completed que coincidan con los filtros del listado.",
		OperationID: "deleteBackgroundJobsByFilter",
		Tags:        []string{"Admin"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Número eliminados", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})

	s.registerRoute(http.MethodGet, "/api/v1/admin/background-jobs/{id}", deps.withPerm("jobs.read")(http.HandlerFunc(handlers.GetBackgroundJobAdmin)), &docs.Route{
		Summary:     "Detalle background job",
		OperationID: "getBackgroundJob",
		Tags:        []string{"Admin"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{jobIDParam},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Detalle del job", Value: docs.GenericObject()},
			http.StatusNotFound:     {Description: "Job no encontrado", Value: docs.ErrorSchema()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})

	s.registerRoute(http.MethodPost, "/api/v1/admin/background-jobs/{id}/retry", deps.withPerm("jobs.manage")(http.HandlerFunc(handlers.RetryBackgroundJobAdmin)), &docs.Route{
		Summary:     "Reencolar background job",
		Description: "Resetea el job a pending (failed, completed o running stale).",
		OperationID: "retryBackgroundJob",
		Tags:        []string{"Admin"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{jobIDParam},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Job reencolado", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})

	s.registerRoute(http.MethodPost, "/api/v1/admin/background-jobs/{id}/cancel", deps.withPerm("jobs.manage")(http.HandlerFunc(handlers.CancelBackgroundJobAdmin)), &docs.Route{
		Summary:     "Cancelar background job",
		Description: "Marca pending/running como failed.",
		OperationID: "cancelBackgroundJob",
		Tags:        []string{"Admin"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{jobIDParam},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Job cancelado", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})

	s.registerRoute(http.MethodDelete, "/api/v1/admin/background-jobs/{id}", deps.withPerm("jobs.manage")(http.HandlerFunc(handlers.DeleteBackgroundJobAdmin)), &docs.Route{
		Summary:     "Eliminar background job",
		Description: "Solo completed o failed.",
		OperationID: "deleteBackgroundJob",
		Tags:        []string{"Admin"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{jobIDParam},
		Responses: map[int]docs.Response{
			http.StatusNoContent:    {Description: "Job eliminado"},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})

	s.registerRoute(http.MethodGet, "/api/v1/admin/autoscaling/events", deps.withPerm("autoscaling.read")(http.HandlerFunc(handlers.ListAutoscalingEventsAdmin)), &docs.Route{
		Summary:     "Eventos del autoscaler interno",
		Description: "Lista auditoría de autoscaling_events (filtros target_type, dry_run).",
		OperationID: "listAutoscalingEvents",
		Tags:        []string{"Admin"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Lista de eventos", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})

	exportIDParam := docs.PathParam("id", "UUID del config export")

	s.registerRoute(http.MethodPost, "/api/v1/admin/config-exports", deps.withPerm("import_export.manage")(http.HandlerFunc(handlers.CreateConfigExport)), &docs.Route{
		Summary:     "Crear export de configuración",
		Description: "Scope selectivo de definiciones. Mode omit → job async; encrypted_payload → sync con passphrase (D10).",
		OperationID: "createConfigExport",
		Tags:        []string{"Admin"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{
			http.StatusAccepted:     {Description: "Export encolado (omit)", Value: docs.GenericObject()},
			http.StatusCreated:      {Description: "Export cifrado completado", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})
	s.registerRoute(http.MethodGet, "/api/v1/admin/config-exports", deps.withPerm("import_export.manage")(http.HandlerFunc(handlers.ListConfigExports)), &docs.Route{
		Summary:     "Listar exports de configuración",
		OperationID: "listConfigExports",
		Tags:        []string{"Admin"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Historial", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})
	s.registerRoute(http.MethodGet, "/api/v1/admin/config-exports/{id}", deps.withPerm("import_export.manage")(http.HandlerFunc(handlers.GetConfigExport)), &docs.Route{
		Summary:     "Detalle de un export",
		OperationID: "getConfigExport",
		Tags:        []string{"Admin"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{exportIDParam},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Export", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})
	s.registerRoute(http.MethodGet, "/api/v1/admin/config-exports/{id}/download", deps.withPerm("import_export.manage")(http.HandlerFunc(handlers.DownloadConfigExport)), &docs.Route{
		Summary:     "Descargar artefacto de export",
		Description: "Stream del blob en S3. Modo C: blob cifrado tal cual (sin descifrar en servidor).",
		OperationID: "downloadConfigExport",
		Tags:        []string{"Admin"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{exportIDParam},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Archivo"},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})
	s.registerRoute(http.MethodPost, "/api/v1/admin/config-exports/{id}/remirror", deps.withPerm("import_export.manage")(http.HandlerFunc(handlers.RemirrorConfigExport)), &docs.Route{
		Summary:     "Reintentar mirror externo de un export",
		OperationID: "remirrorConfigExport",
		Tags:        []string{"Admin"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{exportIDParam},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Mirror actualizado"},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})

	schedIDParam := docs.PathParam("id", "UUID del config export schedule")
	s.registerRoute(http.MethodPost, "/api/v1/admin/config-export-schedules", deps.withPerm("import_export.manage")(http.HandlerFunc(handlers.CreateConfigExportSchedule)), &docs.Route{
		Summary:     "Crear schedule de export",
		OperationID: "createConfigExportSchedule",
		Tags:        []string{"Admin"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{
			http.StatusCreated:      {Description: "Schedule creado"},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})
	s.registerRoute(http.MethodGet, "/api/v1/admin/config-export-schedules", deps.withPerm("import_export.manage")(http.HandlerFunc(handlers.ListConfigExportSchedules)), &docs.Route{
		Summary:     "Listar schedules de export",
		OperationID: "listConfigExportSchedules",
		Tags:        []string{"Admin"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Lista"},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})
	s.registerRoute(http.MethodGet, "/api/v1/admin/config-export-schedules/{id}", deps.withPerm("import_export.manage")(http.HandlerFunc(handlers.GetConfigExportSchedule)), &docs.Route{
		Summary:     "Detalle de schedule",
		OperationID: "getConfigExportSchedule",
		Tags:        []string{"Admin"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{schedIDParam},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Schedule"},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})
	s.registerRoute(http.MethodPatch, "/api/v1/admin/config-export-schedules/{id}", deps.withPerm("import_export.manage")(http.HandlerFunc(handlers.UpdateConfigExportSchedule)), &docs.Route{
		Summary:     "Actualizar schedule",
		OperationID: "updateConfigExportSchedule",
		Tags:        []string{"Admin"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{schedIDParam},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Schedule"},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})
	s.registerRoute(http.MethodDelete, "/api/v1/admin/config-export-schedules/{id}", deps.withPerm("import_export.manage")(http.HandlerFunc(handlers.DeleteConfigExportSchedule)), &docs.Route{
		Summary:     "Borrar schedule",
		OperationID: "deleteConfigExportSchedule",
		Tags:        []string{"Admin"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{schedIDParam},
		Responses: map[int]docs.Response{
			http.StatusNoContent:    {Description: "Borrado"},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})

	importIDParam := docs.PathParam("id", "UUID del config import")

	s.registerRoute(http.MethodPost, "/api/v1/admin/config-imports", deps.withPerm("import_export.manage")(http.HandlerFunc(handlers.CreateConfigImport)), &docs.Route{
		Summary:     "Importar bundle de configuración",
		Description: "Upload multipart (file) o JSON con s3_key. dry_run=true → plan create/update/skip + detected_values; dry_run=false → merge apply. Passphrase solo en memoria (D10).",
		OperationID: "createConfigImport",
		Tags:        []string{"Admin"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Dry-run o fallo con plan"},
			http.StatusCreated:      {Description: "Import aplicado"},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})
	s.registerRoute(http.MethodGet, "/api/v1/admin/config-imports", deps.withPerm("import_export.manage")(http.HandlerFunc(handlers.ListConfigImports)), &docs.Route{
		Summary:     "Listar imports de configuración",
		OperationID: "listConfigImports",
		Tags:        []string{"Admin"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Historial"},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})
	s.registerRoute(http.MethodGet, "/api/v1/admin/config-imports/{id}", deps.withPerm("import_export.manage")(http.HandlerFunc(handlers.GetConfigImport)), &docs.Route{
		Summary:     "Detalle de un import",
		OperationID: "getConfigImport",
		Tags:        []string{"Admin"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{importIDParam},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Import"},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})

	s.registerRoute(http.MethodGet, "/api/v1/audit-events/export", deps.withPerm("audit.read")(http.HandlerFunc(handlers.ExportAuditEvents)), &docs.Route{
		Summary:     "Exportar auditoría",
		Description: "Descarga CSV o NDJSON (format=csv|ndjson, mismos filtros que el listado, límite 5000).",
		OperationID: "exportAuditEvents",
		Tags:        []string{"Admin"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Archivo"},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})
	s.registerRoute(http.MethodGet, "/api/v1/audit-events", deps.withPerm("audit.read")(http.HandlerFunc(handlers.ListAuditEvents)), &docs.Route{
		Summary:     "Listar auditoría de plataforma",
		Description: "Eventos de mutación (quién cambió qué). Filtros: resource_type, resource_id, action, actor_email, limit.",
		OperationID: "listAuditEvents",
		Tags:        []string{"Admin"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Eventos", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})
	s.registerRoute(http.MethodGet, "/api/v1/resource-acl", deps.withAuth(http.HandlerFunc(handlers.GetResourceACL)), &docs.Route{
		Summary:     "Lista de acceso de un recurso",
		Description: "Sin filas, el permiso de rol basta. Con filas, solo esas personas o grupos.",
		OperationID: "getResourceACL",
		Tags:        []string{"Admin"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Lista", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})
	s.registerRoute(http.MethodPut, "/api/v1/resource-acl", deps.withAuth(http.HandlerFunc(handlers.PutResourceACL)), &docs.Route{
		Summary:     "Sustituir la lista de acceso",
		Description: "emails y groups vacíos vuelven a dejar el recurso abierto.",
		OperationID: "putResourceACL",
		Tags:        []string{"Admin"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Lista", Value: docs.GenericObject()},
			http.StatusBadRequest:   docs.BadRequest(),
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})
	s.registerRoute(http.MethodGet, "/api/v1/oidc/providers", deps.withPerm("settings.manage")(http.HandlerFunc(handlers.ListOIDCProvidersAdmin)), &docs.Route{
		Summary:     "Proveedores OpenID Connect",
		OperationID: "listOIDCProviders",
		Tags:        []string{"Admin"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Proveedores", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})
	s.registerRoute(http.MethodPost, "/api/v1/oidc/providers", deps.withPerm("settings.manage")(http.HandlerFunc(handlers.CreateOIDCProvider)), &docs.Route{
		Summary:     "Crear proveedor OpenID Connect",
		OperationID: "createOIDCProvider",
		Tags:        []string{"Admin"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{
			http.StatusCreated:      {Description: "Proveedor", Value: docs.GenericObject()},
			http.StatusBadRequest:   docs.BadRequest(),
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})
	s.registerRoute(http.MethodPut, "/api/v1/oidc/providers/{id}", deps.withPerm("settings.manage")(http.HandlerFunc(handlers.UpdateOIDCProvider)), &docs.Route{
		Summary:     "Actualizar proveedor OpenID Connect",
		OperationID: "updateOIDCProvider",
		Tags:        []string{"Admin"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Proveedor", Value: docs.GenericObject()},
			http.StatusBadRequest:   docs.BadRequest(),
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})
	s.registerRoute(http.MethodDelete, "/api/v1/oidc/providers/{id}", deps.withPerm("settings.manage")(http.HandlerFunc(handlers.DeleteOIDCProvider)), &docs.Route{
		Summary:     "Borrar proveedor OpenID Connect",
		OperationID: "deleteOIDCProvider",
		Tags:        []string{"Admin"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{
			http.StatusNoContent:    {Description: "Borrado"},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})
	s.registerRoute(http.MethodGet, "/api/v1/hitl-requests", deps.withPerm("agents.update")(http.HandlerFunc(handlers.ListPendingHITL)), &docs.Route{
		Summary:     "Aprobaciones de tools pendientes",
		Description: "Llamadas a tools en pausa porque el agente tiene tool_hitl activo.",
		OperationID: "listPendingHITL",
		Tags:        []string{"Admin"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Pendientes", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})
	hitlID := docs.PathParam("id", "UUID de la solicitud HITL")
	s.registerRoute(http.MethodPost, "/api/v1/hitl-requests/{id}", deps.withPerm("agents.update")(http.HandlerFunc(handlers.DecideHITL)), &docs.Route{
		Summary:     "Aprobar o rechazar una tool",
		Description: "Body {decision: approve|reject}. El run que espera continúa o recibe error.",
		OperationID: "decideHITL",
		Tags:        []string{"Admin"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{hitlID},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Decisión aplicada", Value: docs.GenericObject()},
			http.StatusConflict:     {Description: "Ya no está pendiente"},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})
}
