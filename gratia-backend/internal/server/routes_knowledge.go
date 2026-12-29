package server

import (
	"net/http"

	"github.com/getkin/kin-openapi/openapi3"

	"gratia/internal/auth"
	"gratia/internal/docs"
	"gratia/internal/handlers"
)

// registerKnowledgeRoutes wires the knowledge CRUD plus the document-level
// helpers (upload/list/delete/preview/download), the S3 sync trigger and
// the search/reindex endpoints. Specific sub-routes register before the
// generic /knowledge/{id} CRUD so chi's longest-pattern-wins semantics
// keep working as before.
func (s *Server) registerKnowledgeRoutes(deps routeDeps) {
	knowledgeIDParam := docs.PathParam("id", "Identificador del knowledge")

	s.registerRoute(http.MethodPost, "/api/v1/knowledge/import", deps.withPerm("knowledge.update")(http.HandlerFunc(handlers.ImportKnowledgeSnapshot)), nil)
	s.registerRoute(http.MethodGet, "/api/v1/knowledge/{id}/snapshots", deps.withPerm("knowledge.read")(http.HandlerFunc(handlers.ListKnowledgeSnapshots)), nil)
	s.registerRoute(http.MethodPost, "/api/v1/knowledge/{id}/snapshots", deps.withPerm("knowledge.update")(http.HandlerFunc(handlers.PostKnowledgeSnapshot)), nil)
	s.registerRoute(http.MethodPost, "/api/v1/knowledge/{id}/snapshots/{version}/restore", deps.withPerm("knowledge.update")(http.HandlerFunc(handlers.PostKnowledgeSnapshotRestore)), nil)
	s.registerRoute(http.MethodGet, "/api/v1/knowledge/{id}/snapshots/{version}/download", deps.withPerm("knowledge.read")(http.HandlerFunc(handlers.DownloadKnowledgeSnapshot)), nil)
	s.registerRoute(http.MethodDelete, "/api/v1/knowledge/{id}/snapshots/{version}", deps.withPerm("knowledge.update")(http.HandlerFunc(handlers.DeleteKnowledgeSnapshot)), nil)

	s.registerRoute(http.MethodPost, "/api/v1/knowledge/upload", deps.withPerm("knowledge.upload")(http.HandlerFunc(handlers.UploadKnowledge)), &docs.Route{
		Summary:     "Subir knowledge",
		Description: "Sube un archivo, extrae texto con Tika, chunking y guarda.",
		OperationID: "uploadKnowledge",
		Tags:        []string{"Knowledge"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{
			http.StatusCreated:      {Description: "Knowledge procesado", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})

	s.registerRoute(http.MethodPost, "/api/v1/knowledge/{id}/documents/upload", deps.withPerm("knowledge.upload")(http.HandlerFunc(handlers.UploadKnowledgeDocument)), nil)
	s.registerRoute(http.MethodGet, "/api/v1/knowledge/{id}/documents", deps.withPerm("knowledge.read")(http.HandlerFunc(handlers.ListKnowledgeDocuments)), nil)
	s.registerRoute(http.MethodGet, "/api/v1/knowledge/{id}/documents/{docId}/file", deps.withPerm("knowledge.read")(http.HandlerFunc(handlers.DownloadKnowledgeDocument)), nil)
	s.registerRoute(http.MethodGet, "/api/v1/knowledge/{id}/documents/{docId}/preview", deps.withPerm("knowledge.read")(http.HandlerFunc(handlers.PreviewKnowledgeDocument)), nil)
	s.registerRoute(http.MethodPut, "/api/v1/knowledge/{id}/documents/{docId}/acl", deps.withPerm("knowledge.update")(http.HandlerFunc(handlers.PutKnowledgeDocumentACL)), nil)
	s.registerRoute(http.MethodDelete, "/api/v1/knowledge/{id}/documents/{docId}", deps.withPerm("knowledge.upload")(http.HandlerFunc(handlers.DeleteKnowledgeDocument)), nil)
	s.registerRoute(http.MethodPost, "/api/v1/knowledge/{id}/documents/{docId}/retry", deps.withPerm("knowledge.upload")(http.HandlerFunc(handlers.RetryKnowledgeDocument)), nil)
	s.registerRoute(http.MethodGet, "/api/v1/knowledge/{id}/index-runs", deps.withPerm("knowledge.read")(http.HandlerFunc(handlers.ListKnowledgeIndexRuns)), nil)
	s.registerRoute(http.MethodGet, "/api/v1/knowledge/{id}/findings", deps.withPerm("knowledge.read")(http.HandlerFunc(handlers.ListDiscoveryFindings)), nil)
	s.registerRoute(http.MethodGet, "/api/v1/knowledge/{id}/findings/{fid}", deps.withPerm("knowledge.read")(http.HandlerFunc(handlers.GetDiscoveryFinding)), nil)
	s.registerRoute(http.MethodPatch, "/api/v1/knowledge/{id}/findings/{fid}", deps.withPerm("knowledge.findings_manage")(http.HandlerFunc(handlers.UpdateDiscoveryFinding)), nil)
	s.registerRoute(http.MethodPost, "/api/v1/knowledge/{id}/discover", deps.withPerm("knowledge.discovery_scan")(http.HandlerFunc(handlers.RunDiscoveryKnowledge)), nil)
	s.registerRoute(http.MethodGet, "/api/v1/knowledge/{id}/discovery/status", deps.withPerm("knowledge.read")(http.HandlerFunc(handlers.GetDiscoveryStatus)), nil)
	s.registerRoute(http.MethodPost, "/api/v1/knowledge/{id}/probe-di-llm", deps.withPerm("knowledge.update")(http.HandlerFunc(handlers.ProbeKnowledgeDILLM)), nil)
	s.registerRoute(http.MethodGet, "/api/v1/knowledge/{id}/catalog", deps.withPerm("knowledge.read")(http.HandlerFunc(handlers.ListKnowledgeCatalog)), nil)
	s.registerRoute(http.MethodGet, "/api/v1/knowledge/catalog/products", deps.withPerm("knowledge.read")(http.HandlerFunc(handlers.ListAllDataProductsForPicker)), nil)
	s.registerRoute(http.MethodPost, "/api/v1/knowledge/catalog/products", deps.withPerm("knowledge.findings_manage")(http.HandlerFunc(handlers.CreateDataProduct)), nil)
	glossaryIDParam := docs.PathParam("gid", "Glossary term UUID")
	s.registerRoute(http.MethodGet, "/api/v1/knowledge/catalog/glossary", deps.withPerm("knowledge.read")(auth.RequireScope("glossary:read")(http.HandlerFunc(handlers.ListGlossary))), &docs.Route{
		Summary: "List glossary terms", OperationID: "listGlossary", Tags: []string{"Glossary"},
		Security:  []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{http.StatusOK: {Description: "Glossary terms", Value: docs.GenericObject()}, http.StatusUnauthorized: docs.AuthRequired()},
	})
	s.registerRoute(http.MethodPost, "/api/v1/knowledge/catalog/glossary", deps.withPerm("knowledge.findings_manage")(http.HandlerFunc(handlers.CreateGlossary)), &docs.Route{
		Summary: "Create glossary term", OperationID: "createGlossary", Tags: []string{"Glossary"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		RequestBody: &docs.RequestBody{Description: "Glossary term", Required: true, Value: docs.GenericObject()},
		Responses:   map[int]docs.Response{http.StatusCreated: {Description: "Created", Value: docs.GenericObject()}, http.StatusBadRequest: docs.BadRequest()},
	})
	s.registerRoute(http.MethodGet, "/api/v1/knowledge/catalog/glossary/{gid}", deps.withPerm("knowledge.read")(auth.RequireScope("glossary:read")(http.HandlerFunc(handlers.GetGlossary))), &docs.Route{
		Summary: "Get glossary term", OperationID: "getGlossary", Tags: []string{"Glossary"},
		Security:   []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters: openapi3.Parameters{glossaryIDParam},
		Responses:  map[int]docs.Response{http.StatusOK: {Description: "Glossary term", Value: docs.GenericObject()}, http.StatusNotFound: {Description: "Not found", Value: docs.ErrorSchema()}},
	})
	s.registerRoute(http.MethodPatch, "/api/v1/knowledge/catalog/glossary/{gid}", deps.withPerm("knowledge.findings_manage")(http.HandlerFunc(handlers.UpdateGlossary)), &docs.Route{
		Summary: "Update glossary term", OperationID: "updateGlossary", Tags: []string{"Glossary"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{glossaryIDParam},
		RequestBody: &docs.RequestBody{Description: "Fields to update", Required: true, Value: docs.GenericObject()},
		Responses:   map[int]docs.Response{http.StatusOK: {Description: "Updated", Value: docs.GenericObject()}},
	})
	s.registerRoute(http.MethodDelete, "/api/v1/knowledge/catalog/glossary/{gid}", deps.withPerm("knowledge.findings_manage")(http.HandlerFunc(handlers.DeleteGlossary)), &docs.Route{
		Summary: "Delete glossary term", OperationID: "deleteGlossary", Tags: []string{"Glossary"},
		Security:   []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters: openapi3.Parameters{glossaryIDParam},
		Responses:  map[int]docs.Response{http.StatusNoContent: {Description: "Deleted"}},
	})
	s.registerRoute(http.MethodGet, "/api/v1/knowledge/catalog/products/{pid}", deps.withPerm("knowledge.read")(http.HandlerFunc(handlers.GetDataProduct)), nil)
	s.registerRoute(http.MethodPatch, "/api/v1/knowledge/catalog/products/{pid}", deps.withPerm("knowledge.findings_manage")(http.HandlerFunc(handlers.PatchDataProductStatus)), nil)
	s.registerRoute(http.MethodPatch, "/api/v1/knowledge/catalog/products/{pid}/status", deps.withPerm("knowledge.findings_manage")(http.HandlerFunc(handlers.PatchDataProductStatus)), nil)
	s.registerRoute(http.MethodPut, "/api/v1/knowledge/catalog/products/{pid}/attribute-schema", deps.withPerm("data_products.records_write")(http.HandlerFunc(handlers.PutDataProductAttributeSchema)), nil)
	s.registerRoute(http.MethodGet, "/api/v1/knowledge/catalog/products/{pid}/pending-fields", deps.withPerm("knowledge.read")(http.HandlerFunc(handlers.ListDataProductPendingFields)), nil)
	s.registerRoute(http.MethodPost, "/api/v1/knowledge/catalog/products/{pid}/pending-fields/{field}/accept", deps.withPerm("data_products.records_write")(http.HandlerFunc(handlers.AcceptDataProductPendingField)), nil)
	s.registerRoute(http.MethodPost, "/api/v1/knowledge/catalog/products/{pid}/pending-fields/{field}/reject", deps.withPerm("data_products.records_write")(http.HandlerFunc(handlers.RejectDataProductPendingField)), nil)
	s.registerRoute(http.MethodPost, "/api/v1/knowledge/catalog/products/{pid}/certify", deps.withPerm("knowledge.findings_manage")(http.HandlerFunc(handlers.CertifyDataProduct)), nil)
	s.registerRoute(http.MethodPatch, "/api/v1/knowledge/catalog/products/{pid}/consumption", deps.withPerm("knowledge.findings_manage")(http.HandlerFunc(handlers.PatchDataProductContractOps)), nil)
	s.registerRoute(http.MethodGet, "/api/v1/knowledge/catalog/products/{pid}/agents", deps.withPerm("knowledge.read")(http.HandlerFunc(handlers.ListDataProductAgents)), nil)
	s.registerRoute(http.MethodPatch, "/api/v1/knowledge/catalog/products/{pid}/metric-contract", deps.withPerm("knowledge.findings_manage")(http.HandlerFunc(handlers.PatchDataProductMetricContract)), nil)
	s.registerRoute(http.MethodPost, "/api/v1/knowledge/catalog/products/{pid}/test-query", deps.withPerm("knowledge.read")(http.HandlerFunc(handlers.TestSQLDataProductQuery)), nil)
	s.registerRoute(http.MethodPatch, "/api/v1/knowledge/catalog/products/{pid}/quality", deps.withPerm("knowledge.findings_manage")(http.HandlerFunc(handlers.UpdateDataProductQualityRules)), nil)
	s.registerRoute(http.MethodGet, "/api/v1/knowledge/catalog/products/{pid}/lineage", deps.withPerm("knowledge.read")(http.HandlerFunc(handlers.ListDataLineage)), nil)
	s.registerRoute(http.MethodGet, "/api/v1/knowledge/catalog/products/{pid}/knowledge-links", deps.withPerm("knowledge.read")(http.HandlerFunc(handlers.ListDataProductKnowledgeLinks)), nil)
	s.registerRoute(http.MethodPost, "/api/v1/knowledge/catalog/glossary/{gid}/publish", deps.withPerm("knowledge.findings_manage")(http.HandlerFunc(handlers.PublishGlossary)), nil)
	s.registerRoute(http.MethodGet, "/api/v1/knowledge/catalog/unmatched-terms", deps.withPerm("knowledge.read")(http.HandlerFunc(handlers.ListUnmatchedTerms)), nil)
	s.registerRoute(http.MethodPost, "/api/v1/knowledge/catalog/unmatched-terms/queue", deps.withPerm("knowledge.findings_manage")(http.HandlerFunc(handlers.QueueUnmatchedTerm)), nil)
	s.registerRoute(http.MethodGet, "/api/v1/knowledge/catalog/negative-feedback", deps.withPerm("knowledge.read")(http.HandlerFunc(handlers.ListNegativeFeedback)), nil)

	s.registerRoute(http.MethodGet, "/api/v1/knowledge/{id}/data-products", deps.withPerm("knowledge.read")(http.HandlerFunc(handlers.ListKnowledgeDataProductLinks)), nil)
	s.registerRoute(http.MethodPut, "/api/v1/knowledge/{id}/data-products/{pid}", deps.withPerm("data_products.records_write")(http.HandlerFunc(handlers.UpsertKnowledgeDataProductLink)), nil)
	s.registerRoute(http.MethodDelete, "/api/v1/knowledge/{id}/data-products/{pid}", deps.withPerm("data_products.records_write")(http.HandlerFunc(handlers.DeleteKnowledgeDataProductLink)), nil)

	dpIDParam := docs.PathParam("id", "Data Product UUID")
	recIDParam := docs.PathParam("rid", "Record UUID or external_key")
	s.registerRoute(http.MethodGet, "/api/v1/data-products/{id}/row-rules", deps.withPerm("knowledge.read")(http.HandlerFunc(handlers.GetDataProductRowRules)), &docs.Route{
		Summary: "Get Data Product RLS row rules", OperationID: "getDataProductRowRules", Tags: []string{"Data Products"},
		Security: []openapi3.SecurityRequirement{docs.BearerRequirement()}, Parameters: openapi3.Parameters{dpIDParam},
		Responses: map[int]docs.Response{http.StatusOK: {Description: "Row rules", Value: docs.GenericObject()}},
	})
	s.registerRoute(http.MethodPut, "/api/v1/data-products/{id}/row-rules", deps.withPerm("knowledge.update")(http.HandlerFunc(handlers.PutDataProductRowRules)), &docs.Route{
		Summary: "Replace Data Product RLS row rules", OperationID: "putDataProductRowRules", Tags: []string{"Data Products"},
		Security: []openapi3.SecurityRequirement{docs.BearerRequirement()}, Parameters: openapi3.Parameters{dpIDParam},
		RequestBody: &docs.RequestBody{Description: "RLS rules", Required: true, Value: docs.GenericObject()},
		Responses:   map[int]docs.Response{http.StatusOK: {Description: "Updated rules", Value: docs.GenericObject()}},
	})
	s.registerRoute(http.MethodGet, "/api/v1/data-products/{id}/pii", deps.withPerm("knowledge.read")(http.HandlerFunc(handlers.GetDataProductPII)), &docs.Route{
		Summary: "Get Data Product PII rules", OperationID: "getDataProductPII", Tags: []string{"Data Products"},
		Security: []openapi3.SecurityRequirement{docs.BearerRequirement()}, Parameters: openapi3.Parameters{dpIDParam},
		Responses: map[int]docs.Response{http.StatusOK: {Description: "PII rules", Value: docs.GenericObject()}},
	})
	s.registerRoute(http.MethodPut, "/api/v1/data-products/{id}/pii", deps.withPerm("knowledge.update")(http.HandlerFunc(handlers.PutDataProductPII)), &docs.Route{
		Summary: "Update Data Product PII rules", OperationID: "putDataProductPII", Tags: []string{"Data Products"},
		Security: []openapi3.SecurityRequirement{docs.BearerRequirement()}, Parameters: openapi3.Parameters{dpIDParam},
		RequestBody: &docs.RequestBody{Description: "PII entries", Required: true, Value: docs.GenericObject()},
		Responses:   map[int]docs.Response{http.StatusOK: {Description: "Updated PII", Value: docs.GenericObject()}},
	})
	s.registerRoute(http.MethodGet, "/api/v1/data-products/{id}/records", deps.withPerm("data_products.records_read")(http.HandlerFunc(handlers.ListDataProductRecords)), &docs.Route{
		Summary: "List Data Product records (keyset & typed filters)", OperationID: "listDataProductRecords", Tags: []string{"Data Products"},
		Security: []openapi3.SecurityRequirement{docs.BearerRequirement()}, Parameters: openapi3.Parameters{dpIDParam},
		Responses: map[int]docs.Response{http.StatusOK: {Description: "Records page", Value: docs.GenericObject()}, http.StatusUnauthorized: docs.AuthRequired()},
	})
	s.registerRoute(http.MethodPost, "/api/v1/data-products/{id}/records", deps.withPerm("data_products.records_write")(http.HandlerFunc(handlers.UpsertDataProductRecord)), &docs.Route{
		Summary: "Upsert Data Product record", OperationID: "upsertDataProductRecord", Tags: []string{"Data Products"},
		Security: []openapi3.SecurityRequirement{docs.BearerRequirement()}, Parameters: openapi3.Parameters{dpIDParam},
		RequestBody: &docs.RequestBody{Description: "Record payload", Required: true, Value: docs.GenericObject()},
		Responses:   map[int]docs.Response{http.StatusOK: {Description: "Record", Value: docs.GenericObject()}, http.StatusBadRequest: docs.BadRequest(), http.StatusForbidden: docs.AdminRequired()},
	})
	s.registerRoute(http.MethodGet, "/api/v1/data-products/{id}/records/{rid}", deps.withPerm("data_products.records_read")(http.HandlerFunc(handlers.GetDataProductRecord)), &docs.Route{
		Summary: "Get Data Product record", OperationID: "getDataProductRecord", Tags: []string{"Data Products"},
		Security: []openapi3.SecurityRequirement{docs.BearerRequirement()}, Parameters: openapi3.Parameters{dpIDParam, recIDParam},
		Responses: map[int]docs.Response{http.StatusOK: {Description: "Record", Value: docs.GenericObject()}, http.StatusNotFound: {Description: "Not found", Value: docs.ErrorSchema()}},
	})
	s.registerRoute(http.MethodPatch, "/api/v1/data-products/{id}/records/{rid}", deps.withPerm("data_products.records_write")(http.HandlerFunc(handlers.PatchDataProductRecord)), &docs.Route{
		Summary: "Patch Data Product record", OperationID: "patchDataProductRecord", Tags: []string{"Data Products"},
		Security: []openapi3.SecurityRequirement{docs.BearerRequirement()}, Parameters: openapi3.Parameters{dpIDParam, recIDParam},
		RequestBody: &docs.RequestBody{Description: "Partial record values", Required: true, Value: docs.GenericObject()},
		Responses:   map[int]docs.Response{http.StatusOK: {Description: "Updated record", Value: docs.GenericObject()}, http.StatusBadRequest: docs.BadRequest()},
	})
	s.registerRoute(http.MethodDelete, "/api/v1/data-products/{id}/records/{rid}", deps.withPerm("data_products.records_write")(http.HandlerFunc(handlers.DeleteDataProductRecord)), &docs.Route{
		Summary: "Soft-delete Data Product record", OperationID: "deleteDataProductRecord", Tags: []string{"Data Products"},
		Security: []openapi3.SecurityRequirement{docs.BearerRequirement()}, Parameters: openapi3.Parameters{dpIDParam, recIDParam},
		Responses: map[int]docs.Response{http.StatusNoContent: {Description: "Deleted"}},
	})
	s.registerRoute(http.MethodPost, "/api/v1/data-products/{id}/aggregate", deps.withPerm("data_products.records_read")(http.HandlerFunc(handlers.AggregateDataProductRecords)), &docs.Route{
		Summary: "Aggregate Data Product records", OperationID: "aggregateDataProductRecords", Tags: []string{"Data Products"},
		Security: []openapi3.SecurityRequirement{docs.BearerRequirement()}, Parameters: openapi3.Parameters{dpIDParam},
		RequestBody: &docs.RequestBody{Description: "Aggregation spec", Required: true, Value: docs.GenericObject()},
		Responses:   map[int]docs.Response{http.StatusOK: {Description: "Aggregated rows", Value: docs.GenericObject()}},
	})
	s.registerRoute(http.MethodPost, "/api/v1/data-products/{id}/query", deps.withPerm("data_products.records_read")(http.HandlerFunc(handlers.QuerySQLDataProduct)), &docs.Route{
		Summary: "Query SQL Data Product (read-only)", OperationID: "querySQLDataProduct", Tags: []string{"Data Products"},
		Security: []openapi3.SecurityRequirement{docs.BearerRequirement()}, Parameters: openapi3.Parameters{dpIDParam},
		RequestBody: &docs.RequestBody{Description: "SQL query", Required: false, Value: docs.GenericObject()},
		Responses:   map[int]docs.Response{http.StatusOK: {Description: "Query result", Value: docs.GenericObject()}},
	})
	s.registerRoute(http.MethodPost, "/api/v1/data-products/{id}/search", deps.withPerm("data_products.records_read")(http.HandlerFunc(handlers.SearchDataProduct)), &docs.Route{
		Summary: "Search Data Product Knowledge with optional governed SQL", OperationID: "searchDataProduct", Tags: []string{"Data Products"},
		Description: "Body: {query, top_k?, sql?, limit?}. Searches linked Knowledge collections visible to the caller. sql is only supported for sql_query Data Products and adds rows and columns.",
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()}, Parameters: openapi3.Parameters{dpIDParam},
		RequestBody: &docs.RequestBody{Description: "Search query and optional read-only SQL", Required: true, Value: docs.GenericObject()},
		Responses:   map[int]docs.Response{http.StatusOK: {Description: "Knowledge chunks and optional SQL rows", Value: docs.GenericObject()}, http.StatusBadRequest: docs.BadRequest(), http.StatusConflict: {Description: "Data Product not in production or consumption refused"}},
	})
	s.registerRoute(http.MethodPost, "/api/v1/data-products/{id}/materialize", deps.withPerm("data_products.records_write")(http.HandlerFunc(handlers.MaterializeDataProductNow)), &docs.Route{
		Summary: "Materialize Data Product now", OperationID: "materializeDataProductNow", Tags: []string{"Data Products"},
		Security: []openapi3.SecurityRequirement{docs.BearerRequirement()}, Parameters: openapi3.Parameters{dpIDParam},
		Responses: map[int]docs.Response{http.StatusAccepted: {Description: "Enqueued", Value: docs.GenericObject()}},
	})
	s.registerRoute(http.MethodPost, "/api/v1/mcp", deps.withAuth(http.HandlerFunc(handlers.GovernedMCPServerHandler)), &docs.Route{
		Summary: "Governed MCP Server (Streamable HTTP JSON-RPC 2.0)", OperationID: "governedMCPServer", Tags: []string{"MCP"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		RequestBody: &docs.RequestBody{Description: "JSON-RPC 2.0 payload", Required: true, Value: docs.GenericObject()},
		Responses:   map[int]docs.Response{http.StatusOK: {Description: "JSON-RPC response", Value: docs.GenericObject()}, http.StatusUnauthorized: docs.AuthRequired()},
	})
	s.registerRoute(http.MethodGet, "/api/v1/knowledge/{id}/lineage", deps.withPerm("knowledge.read")(http.HandlerFunc(handlers.ListDataLineageByKnowledge)), nil)
	s.registerRoute(http.MethodPost, "/api/v1/knowledge/{id}/sync-s3", deps.withPerm("knowledge.sync")(http.HandlerFunc(handlers.SyncKnowledgeS3)), nil)
	s.registerRoute(http.MethodPost, "/api/v1/knowledge/{id}/sync-drive", deps.withPerm("knowledge.sync")(http.HandlerFunc(handlers.SyncKnowledgeDrive)), nil)
	s.registerRoute(http.MethodPost, "/api/v1/knowledge/{id}/sync-git", deps.withPerm("knowledge.sync")(http.HandlerFunc(handlers.SyncKnowledgeGit)), nil)
	s.registerRoute(http.MethodPost, "/api/v1/knowledge/{id}/sync-web", deps.withPerm("knowledge.sync")(http.HandlerFunc(handlers.SyncKnowledgeWeb)), nil)
	s.registerRoute(http.MethodPost, "/api/v1/knowledge/{id}/sync-rss", deps.withPerm("knowledge.sync")(http.HandlerFunc(handlers.SyncKnowledgeRSS)), nil)
	s.registerRoute(http.MethodPost, "/api/v1/knowledge/{id}/sync-microsoft365", deps.withPerm("knowledge.sync")(http.HandlerFunc(handlers.SyncKnowledgeMicrosoft365)), nil)
	s.registerRoute(http.MethodPost, "/api/v1/knowledge/{id}/sync-azure-blob", deps.withPerm("knowledge.sync")(http.HandlerFunc(handlers.SyncKnowledgeAzureBlob)), nil)
	s.registerRoute(http.MethodPost, "/api/v1/knowledge/{id}/sync-sftp", deps.withPerm("knowledge.sync")(http.HandlerFunc(handlers.SyncKnowledgeSFTP)), nil)
	s.registerRoute(http.MethodPost, "/api/v1/knowledge/{id}/azure-search-test", deps.withPerm("knowledge.probe")(http.HandlerFunc(handlers.TestKnowledgeAzureSearch)), nil)

	s.registerRoute(http.MethodGet, "/api/v1/knowledge/{id}/graph/nodes", deps.withPerm("knowledge.read")(http.HandlerFunc(handlers.ListGraphNodes)), nil)
	s.registerRoute(http.MethodPost, "/api/v1/knowledge/{id}/graph/nodes", deps.withPerm("knowledge.graph_write")(http.HandlerFunc(handlers.CreateGraphNode)), nil)
	s.registerRoute(http.MethodPut, "/api/v1/knowledge/{id}/graph/nodes/{node_id}", deps.withPerm("knowledge.graph_write")(http.HandlerFunc(handlers.UpdateGraphNode)), nil)
	s.registerRoute(http.MethodDelete, "/api/v1/knowledge/{id}/graph/nodes/{node_id}", deps.withPerm("knowledge.graph_write")(http.HandlerFunc(handlers.DeleteGraphNode)), nil)
	s.registerRoute(http.MethodGet, "/api/v1/knowledge/{id}/graph/edges", deps.withPerm("knowledge.read")(http.HandlerFunc(handlers.ListGraphEdges)), nil)
	s.registerRoute(http.MethodPost, "/api/v1/knowledge/{id}/graph/edges", deps.withPerm("knowledge.graph_write")(http.HandlerFunc(handlers.CreateGraphEdge)), nil)
	s.registerRoute(http.MethodDelete, "/api/v1/knowledge/{id}/graph/edges/{edge_id}", deps.withPerm("knowledge.graph_write")(http.HandlerFunc(handlers.DeleteGraphEdge)), nil)
	s.registerRoute(http.MethodPost, "/api/v1/knowledge/{id}/graph/traverse", deps.withPerm("knowledge.graph_write")(http.HandlerFunc(handlers.TraverseGraph)), nil)
	s.registerRoute(http.MethodGet, "/api/v1/knowledge/{id}/graph/mutations", deps.withPerm("knowledge.read")(http.HandlerFunc(handlers.ListGraphMutations)), nil)
	s.registerRoute(http.MethodPost, "/api/v1/knowledge/{id}/graph/mutations/{mid}/retry", deps.withPerm("knowledge.graph_write")(http.HandlerFunc(handlers.RetryGraphMutation)), nil)

	// Fase 4 (T4.5): extraction-config + render endpoints.
	s.registerRoute(http.MethodGet, "/api/v1/knowledge/{id}/graph/extraction-config", deps.withPerm("knowledge.read")(http.HandlerFunc(handlers.GetExtractionConfig)), nil)
	s.registerRoute(http.MethodPut, "/api/v1/knowledge/{id}/graph/extraction-config", deps.withPerm("knowledge.graph_write")(http.HandlerFunc(handlers.PutExtractionConfig)), nil)
	s.registerRoute(http.MethodPost, "/api/v1/knowledge/{id}/graph/extraction-config/test", deps.withPerm("knowledge.graph_write")(http.HandlerFunc(handlers.PostExtractionConfigTest)), nil)
	s.registerRoute(http.MethodGet, "/api/v1/knowledge/{id}/graph/render", deps.withPerm("knowledge.read")(http.HandlerFunc(handlers.GetGraphRender)), nil)

	s.registerRoute(http.MethodPost, "/api/v1/knowledge/{id}/reindex", deps.withPerm("knowledge.reindex")(http.HandlerFunc(handlers.ReindexKnowledge)), &docs.Route{
		Summary:     "Reindexar knowledge",
		Description: "Encola ReindexKnowledgeJob en el worker (chunks + embeddings). Responde 202.",
		OperationID: "reindexKnowledge",
		Tags:        []string{"Knowledge"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{knowledgeIDParam},
		Responses: map[int]docs.Response{
			http.StatusAccepted:     {Description: "Reindex encolado", Value: docs.GenericObject()},
			http.StatusConflict:     {Description: "Index ya en curso", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})

	// Fase 1 (extraction): re-queue ingestion for every document in the
	// collection. Called after an admin toggles extraction_mode on the
	// knowledge so existing docs are re-processed by the new backend.
	s.registerRoute(http.MethodPost, "/api/v1/knowledge/{id}/re-extract", deps.withPerm("knowledge.reindex")(http.HandlerFunc(handlers.ReextractKnowledgeHandler)), &docs.Route{
		Summary:     "Re-extraer documentos",
		Description: "Re-encola la extracción para todos los documentos del knowledge (background_jobs).",
		OperationID: "reextractKnowledge",
		Tags:        []string{"Knowledge"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{knowledgeIDParam},
		Responses: map[int]docs.Response{
			http.StatusAccepted:     {Description: "Jobs encolados", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
			http.StatusForbidden:    docs.AdminRequired(),
		},
	})

	s.registerRoute(http.MethodPost, "/api/v1/knowledge/{id}/search", deps.withPerm("knowledge.test_retrieval")(http.HandlerFunc(handlers.SearchKnowledge)), &docs.Route{
		Summary:     "Buscar en knowledge",
		Description: "B?squeda h?brida (pgvector + trigram) sobre chunks del knowledge.",
		OperationID: "searchKnowledge",
		Tags:        []string{"Knowledge"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{knowledgeIDParam},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Resultados", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})

	s.registerRoute(http.MethodGet, "/api/v1/knowledge/ingest-formats", deps.withPerm("knowledge.read")(http.HandlerFunc(handlers.KnowledgeIngestFormats)), nil)

	s.registerRoute(http.MethodGet, "/api/v1/knowledge", deps.withPerm("knowledge.read")(http.HandlerFunc(handlers.ListKnowledge)), &docs.Route{
		Summary:     "Listar knowledge",
		Description: "Devuelve la lista de documentos knowledge.",
		OperationID: "listKnowledge",
		Tags:        []string{"Knowledge"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Colecci?n de knowledge", Value: docs.GenericArray()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})

	s.registerRoute(http.MethodPost, "/api/v1/knowledge/s3-probe", deps.withPerm("knowledge.probe")(http.HandlerFunc(handlers.ProbeKnowledgeS3)), nil)
	s.registerRoute(http.MethodPost, "/api/v1/knowledge/drive-probe", deps.withPerm("knowledge.probe")(http.HandlerFunc(handlers.ProbeKnowledgeDrive)), nil)
	s.registerRoute(http.MethodPost, "/api/v1/knowledge/git-probe", deps.withPerm("knowledge.probe")(http.HandlerFunc(handlers.ProbeKnowledgeGit)), nil)
	s.registerRoute(http.MethodPost, "/api/v1/knowledge/web-probe", deps.withPerm("knowledge.probe")(http.HandlerFunc(handlers.ProbeKnowledgeWeb)), nil)
	s.registerRoute(http.MethodPost, "/api/v1/knowledge/rss-probe", deps.withPerm("knowledge.probe")(http.HandlerFunc(handlers.ProbeKnowledgeRSS)), nil)
	s.registerRoute(http.MethodPost, "/api/v1/knowledge/microsoft365-probe", deps.withPerm("knowledge.probe")(http.HandlerFunc(handlers.ProbeKnowledgeMicrosoft365)), nil)
	s.registerRoute(http.MethodPost, "/api/v1/knowledge/azure-blob-probe", deps.withPerm("knowledge.probe")(http.HandlerFunc(handlers.ProbeKnowledgeAzureBlob)), nil)
	s.registerRoute(http.MethodPost, "/api/v1/knowledge/sftp-probe", deps.withPerm("knowledge.probe")(http.HandlerFunc(handlers.ProbeKnowledgeSFTP)), nil)
	s.registerRoute(http.MethodPost, "/api/v1/knowledge/azure-search-probe", deps.withPerm("knowledge.probe")(http.HandlerFunc(handlers.ProbeKnowledgeAzureSearch)), nil)

	s.registerRoute(http.MethodPost, "/api/v1/knowledge", deps.withPerm("knowledge.create")(http.HandlerFunc(handlers.CreateKnowledge)), &docs.Route{
		Summary:     "Crear knowledge",
		Description: "Crea un nuevo documento knowledge.",
		OperationID: "createKnowledge",
		Tags:        []string{"Knowledge"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		RequestBody: &docs.RequestBody{Description: "Datos del knowledge", Required: true, Value: docs.GenericObject()},
		Responses: map[int]docs.Response{
			http.StatusCreated:      {Description: "Knowledge creado", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})

	s.registerRoute(http.MethodGet, "/api/v1/knowledge/{id}", deps.withPerm("knowledge.read")(http.HandlerFunc(handlers.GetKnowledge)), &docs.Route{
		Summary:     "Obtener knowledge",
		Description: "Devuelve el detalle de un knowledge.",
		OperationID: "getKnowledge",
		Tags:        []string{"Knowledge"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{knowledgeIDParam},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Detalle de knowledge", Value: docs.GenericObject()},
			http.StatusNotFound:     {Description: "Knowledge inexistente", Value: docs.ErrorSchema()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})

	s.registerRoute(http.MethodPut, "/api/v1/knowledge/{id}", deps.withPerm("knowledge.update")(http.HandlerFunc(handlers.UpdateKnowledge)), &docs.Route{
		Summary:     "Actualizar knowledge",
		Description: "Modifica un knowledge existente.",
		OperationID: "updateKnowledge",
		Tags:        []string{"Knowledge"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{knowledgeIDParam},
		RequestBody: &docs.RequestBody{Description: "Datos a actualizar", Required: true, Value: docs.GenericObject()},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Knowledge actualizado", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})

	s.registerRoute(http.MethodDelete, "/api/v1/knowledge/{id}", deps.withPerm("knowledge.delete")(http.HandlerFunc(handlers.DeleteKnowledge)), &docs.Route{
		Summary:     "Eliminar knowledge",
		Description: "Elimina un knowledge.",
		OperationID: "deleteKnowledge",
		Tags:        []string{"Knowledge"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{knowledgeIDParam},
		Responses: map[int]docs.Response{
			http.StatusNoContent:    {Description: "Knowledge eliminado"},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})
}
