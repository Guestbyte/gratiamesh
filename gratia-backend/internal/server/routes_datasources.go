package server

import (
	"net/http"

	"github.com/getkin/kin-openapi/openapi3"

	"gratia/internal/docs"
	"gratia/internal/handlers"
)

// registerDatasourceRoutes wires both /api/v1/datasources (raw connections)
// and /api/v1/data-retrievers (ingest configurations layered on top of a
// datasource + knowledge). They are kept together because the UI surfaces
// them as a single "data sources" section.
func (s *Server) registerDatasourceRoutes(deps routeDeps) {
	datasourceIDParam := docs.PathParam("id", "Identificador del datasource")

	s.registerRoute(http.MethodGet, "/api/v1/datasources", deps.withPerm("datasources.read")(http.HandlerFunc(handlers.ListDatasources)), &docs.Route{
		Summary:     "Listar datasources",
		Description: "Devuelve la lista de datasources.",
		OperationID: "listDatasources",
		Tags:        []string{"Datasources"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Colecci?n de datasources", Value: docs.GenericArray()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})

	s.registerRoute(http.MethodPost, "/api/v1/datasources", deps.withPerm("datasources.create")(http.HandlerFunc(handlers.CreateDatasource)), &docs.Route{
		Summary:     "Crear datasource",
		Description: "Crea un nuevo datasource.",
		OperationID: "createDatasource",
		Tags:        []string{"Datasources"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		RequestBody: &docs.RequestBody{Description: "Datos del datasource", Required: true, Value: docs.GenericObject()},
		Responses: map[int]docs.Response{
			http.StatusCreated:      {Description: "Datasource creado", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})

	s.registerRoute(http.MethodGet, "/api/v1/datasources/{id}", deps.withPerm("datasources.read")(http.HandlerFunc(handlers.GetDatasource)), &docs.Route{
		Summary:     "Obtener datasource",
		Description: "Devuelve el detalle de un datasource.",
		OperationID: "getDatasource",
		Tags:        []string{"Datasources"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{datasourceIDParam},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Detalle de datasource", Value: docs.GenericObject()},
			http.StatusNotFound:     {Description: "Datasource inexistente", Value: docs.ErrorSchema()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})

	s.registerRoute(http.MethodPut, "/api/v1/datasources/{id}", deps.withPerm("datasources.update")(http.HandlerFunc(handlers.UpdateDatasource)), &docs.Route{
		Summary:     "Actualizar datasource",
		Description: "Modifica un datasource existente.",
		OperationID: "updateDatasource",
		Tags:        []string{"Datasources"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{datasourceIDParam},
		RequestBody: &docs.RequestBody{Description: "Datos a actualizar", Required: true, Value: docs.GenericObject()},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Datasource actualizado", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})

	s.registerRoute(http.MethodDelete, "/api/v1/datasources/{id}", deps.withPerm("datasources.delete")(http.HandlerFunc(handlers.DeleteDatasource)), &docs.Route{
		Summary:     "Eliminar datasource",
		Description: "Elimina un datasource.",
		OperationID: "deleteDatasource",
		Tags:        []string{"Datasources"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{datasourceIDParam},
		Responses: map[int]docs.Response{
			http.StatusNoContent:    {Description: "Datasource eliminado"},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})

	s.registerRoute(http.MethodPost, "/api/v1/datasources/{id}/discover-data-products", deps.withPerm("datasources.read")(deps.withPerm("knowledge.findings_manage")(http.HandlerFunc(handlers.DiscoverDatasourceDataProducts))), &docs.Route{
		Summary: "Discover candidate SQL data products from a Postgres connection",
		Tags:    []string{"datasources", "data-products"},
	})
	s.registerRoute(http.MethodPost, "/api/v1/datasources/{id}/probe", deps.withPerm("datasources.probe")(http.HandlerFunc(handlers.ProbeDatasource)), &docs.Route{
		Summary:     "Probar datasource",
		Description: "Verifica conectividad del datasource.",
		OperationID: "probeDatasource",
		Tags:        []string{"Datasources"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{datasourceIDParam},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Resultado del probe", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})

	retrieverIDParam := docs.PathParam("id", "Identificador del data retriever")
	s.registerRoute(http.MethodGet, "/api/v1/data-retrievers", deps.withPerm("data_retrievers.read")(http.HandlerFunc(handlers.ListDataRetrievers)), &docs.Route{
		Summary:     "Listar data retrievers",
		Description: "Devuelve la lista de configuraciones de ingesta de datos.",
		OperationID: "listDataRetrievers",
		Tags:        []string{"Data Retrievers"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Colecci?n de data retrievers", Value: docs.GenericArray()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})
	s.registerRoute(http.MethodPost, "/api/v1/data-retrievers", deps.withPerm("data_retrievers.create")(http.HandlerFunc(handlers.CreateDataRetriever)), &docs.Route{
		Summary:     "Crear data retriever",
		Description: "Crea una nueva configuraci?n de ingesta vinculada a un datasource y knowledge.",
		OperationID: "createDataRetriever",
		Tags:        []string{"Data Retrievers"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		RequestBody: &docs.RequestBody{Description: "Configuraci?n del retriever", Required: true, Value: &handlers.DataRetrieverRequest{}},
		Responses: map[int]docs.Response{
			http.StatusCreated:      {Description: "Retriever creado", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})
	s.registerRoute(http.MethodGet, "/api/v1/data-retrievers/{id}", deps.withPerm("data_retrievers.read")(http.HandlerFunc(handlers.GetDataRetriever)), &docs.Route{
		Summary:     "Obtener data retriever",
		Description: "Devuelve el detalle de un data retriever.",
		OperationID: "getDataRetriever",
		Tags:        []string{"Data Retrievers"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{retrieverIDParam},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Detalle del retriever", Value: docs.GenericObject()},
			http.StatusNotFound:     {Description: "Retriever inexistente", Value: docs.ErrorSchema()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})
	s.registerRoute(http.MethodPut, "/api/v1/data-retrievers/{id}", deps.withPerm("data_retrievers.update")(http.HandlerFunc(handlers.UpdateDataRetriever)), &docs.Route{
		Summary:     "Actualizar data retriever",
		Description: "Modifica una configuraci?n de ingesta existente.",
		OperationID: "updateDataRetriever",
		Tags:        []string{"Data Retrievers"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{retrieverIDParam},
		RequestBody: &docs.RequestBody{Description: "Datos a actualizar", Required: true, Value: &handlers.DataRetrieverRequest{}},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Retriever actualizado", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})
	s.registerRoute(http.MethodDelete, "/api/v1/data-retrievers/{id}", deps.withPerm("data_retrievers.delete")(http.HandlerFunc(handlers.DeleteDataRetriever)), &docs.Route{
		Summary:     "Eliminar data retriever",
		Description: "Elimina una configuraci?n de ingesta.",
		OperationID: "deleteDataRetriever",
		Tags:        []string{"Data Retrievers"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{retrieverIDParam},
		Responses: map[int]docs.Response{
			http.StatusNoContent:    {Description: "Retriever eliminado"},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})
	s.registerRoute(http.MethodPost, "/api/v1/data-retrievers/{id}/sync", deps.withPerm("data_retrievers.sync")(http.HandlerFunc(handlers.SyncDataRetriever)), &docs.Route{
		Summary:     "Sincronizar data retriever",
		Description: "Encola un trabajo de ingesta para el retriever especificado.",
		OperationID: "syncDataRetriever",
		Tags:        []string{"Data Retrievers"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{retrieverIDParam},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Sincronizaci?n encolada", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})
}
