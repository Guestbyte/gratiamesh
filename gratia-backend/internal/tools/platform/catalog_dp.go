package platform

import (
	"context"
	"encoding/json"

	"gratia/internal/db"
	"gratia/internal/tools"
)

func init() {
	register("catalog.dp.create", runCatalogManage("create_data_product"))
	register("catalog.dp.extend", runCatalogManage("extend_data_product"))
	register("catalog.dp.alter_column", runCatalogManage("alter_data_product_column"))
	register("catalog.dp.delete_column", runCatalogManage("delete_data_product_column"))
}

func runCatalogManage(toolName string) actionFunc {
	return func(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
		t, _ := tools.CatalogManageToolByName(toolName, tools.CatalogToolDeps{
			Queries:              queries,
			CatalogManageEnabled: true,
		})
		return t.Run(ctx, args)
	}
}
