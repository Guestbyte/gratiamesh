// Package hitlgate parks mutating/dangerous tool calls until an operator
// decides, and refuses runs that would touch knowledge marked as containing PII.
package hitlgate

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"gratia/internal/db"
	"gratia/internal/guardrails"
	"gratia/internal/metrics"
	"gratia/internal/runstep"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

// ErrParked is returned when a tool call was inserted as pending and the run
// must stop until ResumeHITLJob continues it.
var ErrParked = errors.New("hitl parked")

// ErrPIIDenied is returned when pii_policy=deny and a linked collection is flagged.
var ErrPIIDenied = errors.New("agent pii_policy denies knowledge marked contains_pii")

// Store is the subset of db.Queries used while parking a tool call.
type Store interface {
	InsertHITLRequest(ctx context.Context, arg db.InsertHITLRequestParams) (db.GratiaHitlRequest, error)
	GetKnowledgeByID(ctx context.Context, id uuid.UUID) (db.GratiaKnowledge, error)
}

// Checkpoint is stored on hitl_requests.checkpoint for ResumeHITLJob.
type Checkpoint struct {
	ToolCallID string          `json:"tool_call_id"`
	ToolName   string          `json:"tool_name"`
	Args       json.RawMessage `json:"args"`
	RiskTier   string          `json:"risk_tier"`
	SessionID  string          `json:"session_id,omitempty"`
}

// Park inserts a pending HITL row when policy requires it and returns ErrParked.
// A nil store or a policy that does not require HITL returns nil immediately.
func Park(ctx context.Context, store Store, agent db.GratiaAgent, runID uuid.UUID, toolName, tier, args, toolCallID, sessionID string) error {
	if store == nil {
		return nil
	}
	policy := guardrails.ParseToolHITL(agent.ToolHitl)
	if tier == "" {
		tier = guardrails.ClassifyTool(toolName, "")
	}
	if !guardrails.RequiresHITL(toolName, tier, policy) {
		return nil
	}
	if runID == uuid.Nil {
		return fmt.Errorf("%w: durable HITL requires agent_runs id", ErrParked)
	}

	hitlStepID := "hitl:" + toolName
	runstep.Emit(ctx, runstep.Step{
		Kind:    "hitl_pending",
		Status:  "running",
		ID:      hitlStepID,
		Tool:    toolName,
		Display: runstep.Prettify(toolName),
	})

	rawArgs := json.RawMessage(args)
	if !json.Valid(rawArgs) {
		rawArgs, _ = json.Marshal(args)
	}
	cp, _ := json.Marshal(Checkpoint{
		ToolCallID: toolCallID,
		ToolName:   toolName,
		Args:       rawArgs,
		RiskTier:   tier,
		SessionID:  sessionID,
	})

	var run uuid.NullUUID
	if runID != uuid.Nil {
		run = uuid.NullUUID{UUID: runID, Valid: true}
	}
	row, err := store.InsertHITLRequest(ctx, db.InsertHITLRequestParams{
		AgentID:     agent.ID,
		RunID:       run,
		ToolName:    toolName,
		RiskTier:    tier,
		ArgsPreview: formatArgsPreview(toolName, args, 240),
		ExpiresAt:   pgtype.Timestamptz{Time: time.Now().UTC().Add(policy.EffectiveTTL()), Valid: true},
		Checkpoint:  cp,
	})
	if err != nil {
		return fmt.Errorf("hitl insert: %w", err)
	}
	metrics.IncHITL("pending")
	go fireWebhook(policy, agent, row)

	return fmt.Errorf("%w: tool %s request %s", ErrParked, toolName, row.ID)
}


// ParkMandatory always parks a tool call for approval (used by agent sandbox policy even when agent.ToolHitl is off).
func ParkMandatory(ctx context.Context, store Store, agent db.GratiaAgent, runID uuid.UUID, toolName, tier, args, toolCallID, sessionID string, ttl time.Duration) error {
	if store == nil {
		return fmt.Errorf("hitl store unavailable (fail closed)")
	}
	if runID == uuid.Nil {
		return fmt.Errorf("%w: durable HITL requires agent_runs id", ErrParked)
	}
	if ttl <= 0 {
		ttl = 15 * time.Minute
	}
	if tier == "" {
		tier = "mutating"
	}
	hitlStepID := "hitl:" + toolName
	runstep.Emit(ctx, runstep.Step{
		Kind:    "hitl_pending",
		Status:  "running",
		ID:      hitlStepID,
		Tool:    toolName,
		Display: runstep.Prettify(toolName),
	})
	rawArgs := json.RawMessage(args)
	if !json.Valid(rawArgs) {
		rawArgs, _ = json.Marshal(args)
	}
	cp, _ := json.Marshal(Checkpoint{
		ToolCallID: toolCallID,
		ToolName:   toolName,
		Args:       rawArgs,
		RiskTier:   tier,
		SessionID:  sessionID,
	})
	row, err := store.InsertHITLRequest(ctx, db.InsertHITLRequestParams{
		AgentID:     agent.ID,
		RunID:       uuid.NullUUID{UUID: runID, Valid: true},
		ToolName:    toolName,
		RiskTier:    tier,
		ArgsPreview: formatArgsPreview(toolName, args, 240),
		ExpiresAt:   pgtype.Timestamptz{Time: time.Now().UTC().Add(ttl), Valid: true},
		Checkpoint:  cp,
	})
	if err != nil {
		return fmt.Errorf("hitl insert: %w", err)
	}
	metrics.IncHITL("pending")
	return fmt.Errorf("%w: tool %s request %s", ErrParked, toolName, row.ID)
}

// Enforce is the durable park entry point (name kept for call-site compat).
// It never polls; operators Decide via API and ResumeHITLJob continues the run.
func Enforce(ctx context.Context, store Store, agent db.GratiaAgent, runID uuid.UUID, toolName, tier, args string) error {
	return Park(ctx, store, agent, runID, toolName, tier, args, "", "")
}

// CheckPII refuses the run when the agent denies PII and a linked collection is flagged.
func CheckPII(ctx context.Context, store Store, agent db.GratiaAgent) error {
	if store == nil || guardrails.NormalizePIIPolicy(agent.PiiPolicy) != "deny" {
		return nil
	}
	for _, id := range agent.KnowledgeIds {
		row, err := store.GetKnowledgeByID(ctx, id)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				continue
			}
			return fmt.Errorf("pii check knowledge %s: %w", id, err)
		}
		if row.ContainsPii {
			return fmt.Errorf("%w: %s", ErrPIIDenied, row.Name)
		}
	}
	return nil
}

func formatArgsPreview(toolName, args string, max int) string {
	switch strings.ToLower(strings.TrimSpace(toolName)) {
	case "create_data_product":
		var p struct {
			Name    string `json:"name"`
			Columns []struct {
				Name string `json:"name"`
				Type string `json:"type"`
			} `json:"columns"`
		}
		if json.Unmarshal([]byte(args), &p) == nil && strings.TrimSpace(p.Name) != "" {
			cols := make([]string, 0, len(p.Columns))
			for _, c := range p.Columns {
				if strings.TrimSpace(c.Name) == "" {
					continue
				}
				if t := strings.TrimSpace(c.Type); t != "" {
					cols = append(cols, c.Name+" ("+t+")")
				} else {
					cols = append(cols, c.Name)
				}
			}
			msg := fmt.Sprintf("¿Quieres que cree el almacén %q con estas columnas: %s?", strings.TrimSpace(p.Name), strings.Join(cols, ", "))
			return redactPreview(msg, max)
		}
	case "delete_data_product_column":
		var p struct {
			DataProduct string `json:"data_product"`
			Column      string `json:"column"`
		}
		if json.Unmarshal([]byte(args), &p) == nil && strings.TrimSpace(p.Column) != "" {
			msg := fmt.Sprintf("¿Eliminar la columna %q del almacén %q? Esta acción es irreversible.", strings.TrimSpace(p.Column), strings.TrimSpace(p.DataProduct))
			return redactPreview(msg, max)
		}
	case "delete_record":
		var p struct {
			DataProduct string `json:"data_product"`
			ExternalKey string `json:"external_key"`
		}
		if json.Unmarshal([]byte(args), &p) == nil && strings.TrimSpace(p.DataProduct) != "" {
			msg := fmt.Sprintf("¿Eliminar el registro %q del almacén %q?", strings.TrimSpace(p.ExternalKey), strings.TrimSpace(p.DataProduct))
			return redactPreview(msg, max)
		}
	}
	return redactPreview(args, max)
}

func redactPreview(s string, max int) string {
	// light scrub; full PII policy redaction can deepen later
	s = strings.TrimSpace(s)
	lower := strings.ToLower(s)
	for _, key := range []string{"password", "secret", "token", "ssn", "dni"} {
		if strings.Contains(lower, key) {
			s = `{"redacted":true}`
			break
		}
	}
	if utf8.RuneCountInString(s) <= max {
		return s
	}
	runes := []rune(s)
	return string(runes[:max]) + "…"
}

func fireWebhook(policy guardrails.ToolHITL, agent db.GratiaAgent, row db.GratiaHitlRequest) {
	url := strings.TrimSpace(policy.WebhookURL)
	if url == "" {
		return
	}
	payload := map[string]any{
		"event":           "hitl.pending",
		"hitl_id":         row.ID.String(),
		"agent_id":        agent.ID.String(),
		"agent_indicator": agent.Indicator,
		"tool_name":       row.ToolName,
		"risk_tier":       row.RiskTier,
		"expires_at":      row.ExpiresAt.Time.UTC().Format(time.RFC3339),
		"approvals_url":   "/admin/operate/approvals",
	}
	if row.RunID.Valid {
		payload["run_id"] = row.RunID.UUID.String()
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return
	}
	req.Header.Set("Content-Type", "application/json")
	if secret := strings.TrimSpace(policy.WebhookSecret); secret != "" {
		req.Header.Set("X-Gratia-Webhook-Secret", secret)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return
	}
	_ = resp.Body.Close()
}
