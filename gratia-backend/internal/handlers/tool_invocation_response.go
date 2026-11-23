package handlers

import (
	"encoding/json"

	"github.com/google/uuid"

	"gratia/internal/db"
)

type ToolInvocationView struct {
	ID             string          `json:"id"`
	CreatedAt      any             `json:"createdAt"`
	RequestID      any             `json:"requestId"`
	AgentID        any             `json:"agentId"`
	AgentName      any             `json:"agentName"`
	AgentIndicator any             `json:"agentIndicator"`
	RunID          any             `json:"runId"`
	SessionID      any             `json:"sessionId"`
	ToolID         any             `json:"toolId"`
	ToolName       string          `json:"toolName"`
	ToolType       string          `json:"toolType"`
	MCPServer      any             `json:"mcpServer"`
	MCPTool        any             `json:"mcpTool"`
	ArgsHash       any             `json:"argsHash"`
	ArgsJSON       json.RawMessage `json:"argsJson,omitempty"`
	ResultText     any             `json:"resultText"`
	LatencyMs      int32           `json:"latencyMs"`
	Ok             bool            `json:"ok"`
	ErrorCode      any             `json:"errorCode"`
	ErrorMessage   any             `json:"errorMessage"`
}

func toolInvocationViewFromRow(row db.ListToolInvocationsRow) ToolInvocationView {
	view := ToolInvocationView{
		ID:             row.ID.String(),
		CreatedAt:      pgJSONTime(row.CreatedAt),
		RequestID:      pgJSONText(row.RequestID),
		AgentID:        pgJSONNullUUID(row.AgentID),
		AgentName:      pgJSONText(row.AgentName),
		AgentIndicator: pgJSONText(row.AgentIndicator),
		RunID:          pgJSONNullUUID(row.RunID),
		SessionID:      pgJSONNullUUID(row.SessionID),
		ToolID:         pgJSONNullUUID(row.ToolID),
		ToolName:       row.ToolName,
		ToolType:       row.ToolType,
		MCPServer:      pgJSONText(row.MCPServer),
		MCPTool:        pgJSONText(row.MCPTool),
		ArgsHash:       pgJSONText(row.ArgsHash),
		ResultText:     pgJSONText(row.ResultText),
		LatencyMs:      row.LatencyMs,
		Ok:             row.Ok,
		ErrorCode:      pgJSONText(row.ErrorCode),
		ErrorMessage:   pgJSONText(row.ErrorMessage),
	}
	if len(row.ArgsJSON) > 0 {
		view.ArgsJSON = json.RawMessage(row.ArgsJSON)
	}
	return view
}

func pgJSONNullUUID(id uuid.NullUUID) any {
	if !id.Valid {
		return nil
	}
	return id.UUID.String()
}
