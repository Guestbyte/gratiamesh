package tools

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"strings"
	"time"

	"gratia/internal/agents"
	"gratia/internal/db"
	"gratia/internal/tools/websearch"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

const KnowledgeViaWeb = "web"

// WebSearchTool builds an agents.Tool for tool_type=web_search.
func WebSearchTool(queries *db.Queries, row db.GratiaTool) (agents.Tool, error) {
	cfg, err := websearch.ParseConfig(row.Config)
	if err != nil {
		return agents.Tool{}, err
	}
	description := strings.TrimSpace(row.Description.String)
	if description == "" {
		description = fmt.Sprintf("Search the public web via %s. Returns titles, URLs, snippets, and an optional answer.", cfg.Provider)
	}
	toolID := row.ID
	toolName := row.Name
	params := map[string]interface{}{
		"type": "object",
		"properties": map[string]interface{}{
			"query": map[string]interface{}{
				"type":        "string",
				"description": "Search query",
			},
			"max_results": map[string]interface{}{
				"type":        "integer",
				"description": "Optional cap on results (clamped by admin max_results)",
				"minimum":     1,
			},
		},
		"required": []string{"query"},
	}
	return agents.Tool{
		Name:        row.Name,
		Description: description,
		Parameters:  params,
		RiskTier:    "read",
		Run: func(ctx context.Context, args json.RawMessage) (string, error) {
			ctx = agents.WithToolExecMeta(ctx, agents.ToolExecMeta{Backend: "web_search", ToolType: "web_search"})
			ctx = agents.WithToolInvocationTool(ctx, toolID, toolName)
			return runWebSearch(ctx, queries, toolID, toolName, cfg, args)
		},
	}, nil
}

func runWebSearch(ctx context.Context, queries *db.Queries, toolID uuid.UUID, toolName string, cfg websearch.Config, args json.RawMessage) (string, error) {
	var in struct {
		Query      string `json:"query"`
		MaxResults int    `json:"max_results"`
	}
	if err := json.Unmarshal(args, &in); err != nil {
		return "", fmt.Errorf("invalid args: %w", err)
	}
	start := time.Now()
	resp, err := websearch.Run(ctx, toolID, cfg, in.Query, in.MaxResults)
	latency := int32(time.Since(start).Milliseconds())
	out := ""
	if err == nil {
		out, err = websearch.MarshalResponse(resp)
	}
	recordWebSearchInvocation(ctx, queries, toolID, toolName, args, out, latency, err)
	if err != nil {
		return "", err
	}
	recordWebCitations(ctx, resp)
	return out, nil
}

func recordWebCitations(ctx context.Context, resp websearch.Response) {
	t := agents.RunTraceFromContext(ctx)
	if t == nil {
		return
	}
	for _, r := range resp.Results {
		t.RecordCitationHit(agents.CitationHit{
			SourceURI: r.URL,
			FileName:  r.Title,
			Snippet:   r.Snippet,
			Score:     r.Score,
			Via:       KnowledgeViaWeb,
		})
	}
}

func recordWebSearchInvocation(ctx context.Context, queries *db.Queries, toolID uuid.UUID, toolName string, args json.RawMessage, result string, latencyMS int32, callErr error) {
	if queries == nil {
		return
	}
	scope, _ := agents.ToolInvocationScopeFromContext(ctx)
	ok := callErr == nil
	errCode := pgtype.Text{}
	errMsg := pgtype.Text{}
	if callErr != nil {
		code := "error"
		if strings.Contains(callErr.Error(), "quota_exceeded") {
			code = "quota_exceeded"
		}
		errCode = pgtype.Text{String: code, Valid: true}
		msg := callErr.Error()
		if len(msg) > 500 {
			msg = msg[:500]
		}
		errMsg = pgtype.Text{String: msg, Valid: true}
	}
	sum := sha256.Sum256(args)
	argsHash := hex.EncodeToString(sum[:])
	argsJSON := args
	if len(argsJSON) > 8192 {
		argsJSON = argsJSON[:8192]
	}
	resultStored := pgtype.Text{}
	if trimmed := strings.TrimSpace(result); trimmed != "" {
		if len(trimmed) > 16384 {
			trimmed = trimmed[:16384]
		}
		resultStored = pgtype.Text{String: trimmed, Valid: true}
	}
	_, err := queries.InsertToolInvocation(ctx, db.InsertToolInvocationParams{
		RequestID:    pgtype.Text{String: scope.RequestID, Valid: scope.RequestID != ""},
		AgentID:      nullUUIDOr(scope.AgentID),
		RunID:        nullUUIDOr(scope.RunID),
		SessionID:    nullUUIDOr(scope.SessionID),
		ToolID:       uuid.NullUUID{UUID: toolID, Valid: toolID != uuid.Nil},
		ToolName:     toolName,
		ToolType:     "web_search",
		ArgsHash:     pgtype.Text{String: argsHash, Valid: true},
		ArgsJSON:     argsJSON,
		ResultText:   resultStored,
		LatencyMs:    latencyMS,
		Ok:           ok,
		ErrorCode:    errCode,
		ErrorMessage: errMsg,
	})
	if err != nil {
		log.Printf("[tools/web_search] audit_fail tool=%q err=%v", toolName, err)
	}
}

func nullUUIDOr(id uuid.UUID) uuid.NullUUID {
	if id == uuid.Nil {
		return uuid.NullUUID{}
	}
	return uuid.NullUUID{UUID: id, Valid: true}
}
