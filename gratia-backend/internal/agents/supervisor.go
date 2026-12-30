package agents

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strings"

	"gratia/internal/agents/contextpolicy"
	"gratia/internal/agents/memory"
	"gratia/internal/guardrails"
	"gratia/internal/metrics"
	"gratia/internal/observability"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/components/retriever"
	"github.com/cloudwego/eino/schema"
	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
)

type ToolFunc func(ctx context.Context, args json.RawMessage) (string, error)

type Tool struct {
	Name        string
	Description string
	Parameters  map[string]interface{}
	// RiskTier is read, mutating, or dangerous. Empty is classified from the name.
	RiskTier string
	Run      ToolFunc
}

type SupervisorConfig struct {
	AgentID      uuid.UUID
	AgentName    string
	SystemPrompt string
	Tools        []Tool
	// ToolCatalog is the full permitted tool set (pre Tool-RAG filter). Used to
	// mid-run expand after gm_discover_tools. Nil/empty disables expand.
	ToolCatalog []Tool
	// MaxActiveTools caps Tools after expand (0 = DefaultMaxActiveTools).
	MaxActiveTools int
	// MaxExpandPerDiscover caps newly injected tools per discover call (0 = ToolTopK or 8).
	MaxExpandPerDiscover int
	SubAgents            map[string]*SubAgent
	MessageStore         memory.Store
	Retriever            retriever.Retriever
	ChatModel            model.ToolCallingChatModel
	// RagMode controls pre-inject retrieval (always / tool_only / auto).
	RagMode string
	// MaxToolIters caps ReAct-style tool rounds on leaf agents (default 10).
	// Prefer RunBudget.MaxToolRounds when set; this field is a legacy override.
	MaxToolIters int
	// RunBudget enforces G1.6 spend_cap / max_retries during the run (nil = defaults only).
	RunBudget *guardrails.RunBudget
	// RequireRAGCitation forces a refusal when a knowledge search returned no verified sources.
	RequireRAGCitation bool
	// OutputSchema, when non-empty JSON Schema bytes, validates the final assistant message.
	OutputSchema []byte
	// SchemaOK / SchemaError are filled on the output after post-validate (for traces).

	// ChatMemoryLimit is the sliding window size for MessageStore.GetMessages (default 20).
	ChatMemoryLimit int32
	// ContextPolicy trims tool results, summarizes history, caps RAG (nil = defaults).
	ContextPolicy *contextpolicy.Policy
	// ExecutionGate runs before any memory, retrieval, or model work. Runtime wiring
	// sets this to the persisted global kill-switch check; nil keeps graph unit use simple.
	ExecutionGate func(context.Context) error
	// ApproveTool, when set, may park a mutating/dangerous call for durable HITL.
	// Return ErrToolParked to stop the round after parking remaining HITL tools.
	// Any other non-nil error skips execution and is returned to the model as the tool result.
	ApproveTool func(ctx context.Context, toolName, riskTier, args, toolCallID string) error
	// StreamEmit, when set, receives assistant text deltas from the model stream.
	// Tool-call rounds are not forwarded. Nil keeps a single blocking Generate.
	StreamEmit func(*schema.Message)
}

type SubAgent struct {
	Indicator string
	Name      string
	Prompt    string
	Run       func(ctx context.Context, messages []*schema.Message) (*schema.Message, error)
}

type SupervisorGraph struct {
	config SupervisorConfig
}

func NewSupervisorGraph(config SupervisorConfig) *SupervisorGraph {
	return &SupervisorGraph{config: config}
}

type SupervisorInput struct {
	SessionID uuid.UUID
	UserQuery string
}

type SupervisorOutput struct {
	Message         *schema.Message
	ToolCalls       []schema.ToolCall
	CalledAgent     string
	CalledAgentName string
	KnowledgeIDs    []string
	KnowledgeHits   []KnowledgeHit
	Citations       []CitationHit
	// GuardrailKind is set when the run was stopped or rewritten by a guardrail
	// (spend_cap, max_retries, require_rag_citation, output_schema).
	GuardrailKind   string
	guardrailReason string
	ToolRounds      int
	SchemaOK        *bool
	SchemaError     string
}

func (g *SupervisorGraph) Invoke(ctx context.Context, input SupervisorInput) (*SupervisorOutput, error) {
	if g.config.ExecutionGate != nil {
		if err := g.config.ExecutionGate(ctx); err != nil {
			return nil, fmt.Errorf("runtime execution gate: %w", err)
		}
	}
	limit := g.config.ChatMemoryLimit
	if limit <= 0 {
		limit = 20
	}
	msgs, err := g.config.MessageStore.GetMessages(ctx, input.SessionID, limit)
	if err != nil {
		return nil, fmt.Errorf("load memory: %w", err)
	}
	pol := g.config.ContextPolicy
	if pol == nil {
		pol = contextpolicy.Defaults()
	}
	ctx = withProgressTracker(ctx, pol, g.config.Tools, g.config.SubAgents)
	if pol.SummarizeWhenMessagesGt > 0 && len(msgs) > pol.SummarizeWhenMessagesGt {
		if strings.EqualFold(strings.TrimSpace(pol.SummarizeMode), "llm") && g.config.ChatModel != nil {
			var sumErr error
			msgs, sumErr = contextpolicy.ApplyHistoryLLM(ctx, msgs, pol, func(c context.Context, old []*schema.Message) (string, error) {
				return contextpolicy.SummarizeMessagesLLM(c, g.config.ChatModel, old)
			})
			if sumErr != nil {
				log.Printf("[agents/supervisor] llm summarize failed agent=%s: %v", g.config.AgentID, sumErr)
				msgs = contextpolicy.ApplyHistory(msgs, pol)
				metrics.AddContextPolicySummary("extractive")
			} else {
				metrics.AddContextPolicySummary("llm")
			}
		} else {
			msgs = contextpolicy.ApplyHistory(msgs, pol)
			metrics.AddContextPolicySummary("extractive")
		}
	}

	// Observability: playground agent path enriches attachments via
	// chatmedia.EnrichEinoMessage; if images never reach UserInputMultiContent
	// the model often replies "I cannot see the image".
	for i := len(msgs) - 1; i >= 0; i-- {
		m := msgs[i]
		if m == nil || m.Role != schema.User {
			continue
		}
		if n := len(m.UserInputMultiContent); n > 0 {
			images := 0
			for _, p := range m.UserInputMultiContent {
				if p.Type == schema.ChatMessagePartTypeImageURL && p.Image != nil {
					images++
				}
			}
			log.Printf("[agents/supervisor] multimodal agent=%s user_parts=%d image_parts=%d",
				g.config.AgentID, n, images)
		}
		break
	}

	// User turn is persisted by the handler (with optional vision attachments).
	if strings.TrimSpace(input.UserQuery) != "" {
		msgs = append(msgs, &schema.Message{
			Role:    schema.User,
			Content: input.UserQuery,
		})
	}

	if g.config.SystemPrompt != "" {
		sys := &schema.Message{
			Role:    schema.System,
			Content: g.config.SystemPrompt,
		}
		msgs = append([]*schema.Message{sys}, msgs...)
	}

	retrievalQuery := strings.TrimSpace(input.UserQuery)
	if retrievalQuery == "" {
		for i := len(msgs) - 1; i >= 0; i-- {
			if msgs[i].Role == schema.User && strings.TrimSpace(msgs[i].Content) != "" {
				retrievalQuery = msgs[i].Content
				break
			}
		}
	}

	ragAttempted := g.config.Retriever != nil && retrievalQuery != "" && ShouldPreInjectRAG(g.config.RagMode, retrievalQuery)
	if ragAttempted {
		retrieveCtx, retrieveSpan := observability.StartSpan(ctx, "retriever.hybrid",
			attribute.String("langfuse.trace.name", "retriever.hybrid"),
			attribute.String("langsmith.trace.name", "retriever.hybrid"),
			attribute.String("langfuse.observation.type", "span"),
			attribute.String("langsmith.span.kind", "retriever"),
			attribute.String("agent.id", g.config.AgentID.String()),
			attribute.Int("retriever.query_chars", len(retrievalQuery)),
		)
		docs, err := g.config.Retriever.Retrieve(retrieveCtx, retrievalQuery)
		switch {
		case err != nil:
			retrieveSpan.RecordError(err)
			log.Printf("[agents/supervisor] retrieval failed agent=%s query_chars=%d: %v",
				g.config.AgentID, len(retrievalQuery), err)
		case len(docs) == 0:
			retrieveSpan.SetAttributes(attribute.Int("retriever.docs", 0))
			log.Printf("[agents/supervisor] retrieval returned 0 chunks agent=%s query_chars=%d",
				g.config.AgentID, len(retrievalQuery))
		default:
			knowledgeIDs := make(map[string]int, 4)
			totalChars := 0
			for _, d := range docs {
				if d == nil {
					continue
				}
				totalChars += len(d.Content)
				if id, ok := knowledgeIDFromDocMeta(d); ok {
					knowledgeIDs[id]++
				}
			}
			retrieveSpan.SetAttributes(
				attribute.Int("retriever.docs", len(docs)),
				attribute.Int("retriever.context_chars", totalChars),
			)
			observability.AnnotateObservationIO(retrieveSpan, retrievalQuery, fmt.Sprintf("docs=%d knowledge_ids=%v", len(docs), knowledgeIDs))
			// Attribute only collections with strong semantic signal — not every
			// weak RRF/trigram hit across all linked knowledges.
			RecordKnowledgeDocs(ctx, docs, KnowledgeViaPreinject, MinVectorScorePreinject)
			log.Printf("[agents/supervisor] retrieval ok agent=%s query_chars=%d docs=%d context_chars=%d knowledge_ids=%v attributed=%v",
				g.config.AgentID, len(retrievalQuery), len(docs), totalChars, knowledgeIDs, RunTraceFromContext(ctx).KnowledgeIDsCopy())
			var body strings.Builder
			for _, d := range docs {
				if d == nil {
					continue
				}
				body.WriteString("- ")
				body.WriteString(d.Content)
				body.WriteByte('\n')
			}
			rawCtx := body.String()
			if pol := g.config.ContextPolicy; pol != nil {
				rawCtx = contextpolicy.CapRAGContextWithMetric(rawCtx, pol.MaxRAGChars, metrics.AddContextPolicyRAGTruncated)
			}
			ctxText := WrapUntrustedRAG(rawCtx)
			msgs = append(msgs, &schema.Message{
				Role:    schema.System,
				Content: ctxText,
			})
		}
		retrieveSpan.End()
	}

	var out *SupervisorOutput
	var invokeErr error
	if g.config.ChatModel != nil {
		if len(g.config.SubAgents) > 0 {
			out, invokeErr = g.invokeWithRouting(ctx, msgs, retrievalQuery)
		} else {
			out, invokeErr = g.invokeLeaf(ctx, msgs)
		}
	} else {
		out = &SupervisorOutput{
			Message: &schema.Message{
				Role:    schema.Assistant,
				Content: "No LLM configured for this agent.",
			},
		}
	}
	if invokeErr != nil {
		return nil, invokeErr
	}
	if out != nil {
		if hits := RunTraceFromContext(ctx).KnowledgeHitsCopy(); len(hits) > 0 {
			ids := make([]string, len(hits))
			for i, h := range hits {
				ids[i] = h.ID
			}
			out.KnowledgeIDs = ids
			out.KnowledgeHits = hits
		}
		trace := RunTraceFromContext(ctx)
		out.Citations = trace.CitationsCopy()
		if out.GuardrailKind != "" {
			emitGuardrailStep(ctx, "", out.GuardrailKind, out.guardrailReason)
		}
		// Default RAG pre-injects on every turn; a bare greeting is still conversational.
		if ragAttempted && isSocialGreeting(retrievalQuery) {
			ragAttempted = false
		}
		applyRequireRAGCitation(out, g.config.RequireRAGCitation, trace.ToolExecutionsCopy(), ragAttempted)
		if out.GuardrailKind == guardrails.KindRequireRAGCitation {
			emitGuardrailStep(ctx, "", out.GuardrailKind, "Knowledge search returned 0 verified sources")
		}
		applyOutputSchema(out, g.config.OutputSchema)
		if out.GuardrailKind == guardrails.KindOutputSchema {
			reason := "Final answer does not match the configured output schema"
			if out.SchemaError != "" {
				reason += ": " + out.SchemaError
			}
			emitGuardrailStep(ctx, "", out.GuardrailKind, reason)
		}
	}
	return out, nil
}

// knowledgeIDFromDocMeta extracts the knowledge_id from a retriever document
// metadata map (set by internal/retrieval/eino_adapter.go). Returns
// ("", false) when the doc has no metadata or no recognisable id. Used by
// the retrieval logging block above to report which knowledges contributed
// chunks to the prompt.
func truncateForTelemetry(s string, max int) string {
	s = strings.TrimSpace(s)
	if max <= 0 || len(s) <= max {
		return s
	}
	return s[:max] + "…"
}

func knowledgeIDFromDocMeta(d *schema.Document) (string, bool) {
	if d == nil || d.MetaData == nil {
		return "", false
	}
	v, ok := d.MetaData["knowledge_id"]
	if !ok {
		return "", false
	}
	switch x := v.(type) {
	case string:
		s := strings.TrimSpace(x)
		if s == "" {
			return "", false
		}
		return s, true
	case fmt.Stringer:
		s := strings.TrimSpace(x.String())
		if s == "" {
			return "", false
		}
		return s, true
	}
	return "", false
}
