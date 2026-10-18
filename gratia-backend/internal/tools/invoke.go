package tools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"gratia/internal/agents"
	"gratia/internal/db"

	"github.com/google/uuid"
)

var (
	// ErrToolNotFound is returned when the tool row is missing.
	ErrToolNotFound = errors.New("tool not found")
	// ErrToolDisabled is returned when the catalog tool is disabled.
	ErrToolDisabled = errors.New("tool disabled")
	// ErrToolTypeUnsupported is returned for non-mcp types on the HTTP path.
	ErrToolTypeUnsupported = errors.New("tool type not supported for http invoke")
)

// InvokeResult is the outcome of a synchronous tool execution.
type InvokeResult struct {
	Result       string
	InvocationID uuid.UUID // best-effort; may be Nil if audit insert failed
	LatencyMS    int64
}

// Invoke runs a catalog tool by ID (MCP only in V1). Reused by agent paths,
// Function URL, and (later) webhook tool_invoke.
func Invoke(ctx context.Context, queries *db.Queries, toolID uuid.UUID, args json.RawMessage) (InvokeResult, error) {
	if queries == nil {
		return InvokeResult{}, fmt.Errorf("tools.Invoke: queries required")
	}
	row, err := queries.GetToolByID(ctx, toolID)
	if err != nil {
		return InvokeResult{}, ErrToolNotFound
	}
	if !row.Enabled {
		return InvokeResult{}, ErrToolDisabled
	}
	switch row.ToolType {
	case "mcp":
		return invokeMCP(ctx, queries, row, args)
	case "platform":
		return InvokeResult{}, fmt.Errorf("%w: platform", ErrToolTypeUnsupported)
	default:
		return InvokeResult{}, fmt.Errorf("%w: %s", ErrToolTypeUnsupported, row.ToolType)
	}
}

func invokeMCP(ctx context.Context, queries *db.Queries, row db.GratiaTool, args json.RawMessage) (InvokeResult, error) {
	tool, err := MCPTool(ctx, queries, row)
	if err != nil {
		return InvokeResult{}, err
	}
	start := time.Now()
	out, err := tool.Run(ctx, args)
	res := InvokeResult{
		Result:    out,
		LatencyMS: time.Since(start).Milliseconds(),
	}
	return res, err
}

// WithHTTPInvokeScope attaches audit scope for Function URL invokes (no agent).
func WithHTTPInvokeScope(ctx context.Context, userID, toolID uuid.UUID, toolName string) context.Context {
	return withInvokeScope(ctx, "thttp:"+userID.String(), toolID, toolName)
}

// WithAdminTryScope attaches audit scope for admin POST /tools/{id}/invoke.
func WithAdminTryScope(ctx context.Context, userID, toolID uuid.UUID, toolName string) context.Context {
	return withInvokeScope(ctx, "ttry:"+userID.String(), toolID, toolName)
}

// WithWebhookToolScope attaches audit scope for inbound webhook tool_invoke.
func WithWebhookToolScope(ctx context.Context, deliveryID, toolID uuid.UUID, toolName string) context.Context {
	return withInvokeScope(ctx, "thook:"+deliveryID.String(), toolID, toolName)
}

func withInvokeScope(ctx context.Context, reqID string, toolID uuid.UUID, toolName string) context.Context {
	return agents.WithToolInvocationScope(ctx, agents.ToolInvocationScope{
		RequestID: reqID,
		ToolID:    toolID,
		ToolName:  toolName,
	})
}
