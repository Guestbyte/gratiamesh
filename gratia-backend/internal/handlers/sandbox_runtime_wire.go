package handlers

import (
	"context"
	"encoding/json"

	"gratia/internal/db"
	sandboxruntime "gratia/internal/sandbox/runtime"
	"gratia/internal/tools/platform"
)

func init() {
	sandboxruntime.SetPlatformToolRunner(func(ctx context.Context, q *db.Queries, row db.GratiaTool, args json.RawMessage) (string, error) {
		tool, err := platform.PlatformTool(ctx, q, row)
		if err != nil {
			return "", err
		}
		return tool.Run(ctx, args)
	})
}
