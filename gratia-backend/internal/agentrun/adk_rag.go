package agentrun

import (
	"context"
	"log"
	"strings"

	"gratia/internal/agents"
	"gratia/internal/retrieval"

	"github.com/cloudwego/eino/adk"
	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"
	"github.com/google/uuid"
)

// ragMiddleware is an ADK ChatModelAgentMiddleware that injects retrieved
// context into the system messages before each model call. It is the
// adapter-friendly successor to the in-line RAG pre-inject logic that
// lived in agents/supervisor.go (pre-E3).
//
// Behavior parity with the previous in-line implementation:
//   - nil retriever: no-op
//   - retriever error: log and continue (do not fail the turn)
//   - zero docs: log and continue (no system message appended)
//   - non-zero docs: append a "Retrieved context:\n- <doc>\n..." system
//     message and report knowledge_id counts via the same log format
//     the supervisor used.
type ragMiddleware struct {
	retriever *retrieval.EinoHybridRetriever
	agentID   uuid.UUID
	agentName string
	// ragMode is the agent's retrieval strategy: "always" (default),
	// "tool_only" (skip pre-inject; rely on search_knowledge tool), or
	// "auto" (heuristic on the query).
	ragMode string
}

// NewRAGMiddleware builds an ADK middleware that pre-injects hybrid RAG
// results for the given retriever. The retriever may be nil (then the
// middleware is a no-op). ragMode follows agents.NormalizeRagMode; pass
// empty for the default ("always").
func NewRAGMiddleware(r *retrieval.EinoHybridRetriever, agentID uuid.UUID, agentName, ragMode string) adk.ChatModelAgentMiddleware {
	return ragMiddleware{retriever: r, agentID: agentID, agentName: agentName, ragMode: ragMode}
}

// BeforeAgent: no-op.
func (m ragMiddleware) BeforeAgent(ctx context.Context, runCtx *adk.ChatModelAgentContext) (context.Context, *adk.ChatModelAgentContext, error) {
	return ctx, runCtx, nil
}

// AfterAgent: no-op.
func (m ragMiddleware) AfterAgent(ctx context.Context, state *adk.ChatModelAgentState) (context.Context, error) {
	return ctx, nil
}

// BeforeModelRewriteState injects retrieved context.
func (m ragMiddleware) BeforeModelRewriteState(ctx context.Context, state *adk.ChatModelAgentState, mc *adk.ModelContext) (context.Context, *adk.ChatModelAgentState, error) {
	if m.retriever == nil || state == nil {
		return ctx, state, nil
	}
	query := extractLastUserContent(state.Messages)
	if query == "" {
		return ctx, state, nil
	}
	if !agents.ShouldPreInjectRAG(m.ragMode, query) {
		return ctx, state, nil
	}
	docs, err := m.retriever.Retrieve(ctx, query)
	if err != nil {
		log.Printf("[agentrun/rag] retrieval failed agent=%s query_chars=%d: %v",
			m.agentID, len(query), err)
		return ctx, state, nil
	}
	if len(docs) == 0 {
		log.Printf("[agentrun/rag] retrieval returned 0 chunks agent=%s query_chars=%d",
			m.agentID, len(query))
		return ctx, state, nil
	}
	state.Messages = append(state.Messages, buildRetrievedContextSystemMessage(docs))
	return ctx, state, nil
}

// AfterModelRewriteState: no-op.
func (m ragMiddleware) AfterModelRewriteState(ctx context.Context, state *adk.ChatModelAgentState, mc *adk.ModelContext) (context.Context, *adk.ChatModelAgentState, error) {
	return ctx, state, nil
}

// WrapInvokableToolCall: no-op.
func (m ragMiddleware) WrapInvokableToolCall(ctx context.Context, endpoint adk.InvokableToolCallEndpoint, tCtx *adk.ToolContext) (adk.InvokableToolCallEndpoint, error) {
	return endpoint, nil
}

// WrapStreamableToolCall: no-op.
func (m ragMiddleware) WrapStreamableToolCall(ctx context.Context, endpoint adk.StreamableToolCallEndpoint, tCtx *adk.ToolContext) (adk.StreamableToolCallEndpoint, error) {
	return endpoint, nil
}

// WrapEnhancedInvokableToolCall: no-op.
func (m ragMiddleware) WrapEnhancedInvokableToolCall(ctx context.Context, endpoint adk.EnhancedInvokableToolCallEndpoint, tCtx *adk.ToolContext) (adk.EnhancedInvokableToolCallEndpoint, error) {
	return endpoint, nil
}

// WrapEnhancedStreamableToolCall: no-op.
func (m ragMiddleware) WrapEnhancedStreamableToolCall(ctx context.Context, endpoint adk.EnhancedStreamableToolCallEndpoint, tCtx *adk.ToolContext) (adk.EnhancedStreamableToolCallEndpoint, error) {
	return endpoint, nil
}

// WrapModel: no-op.
func (m ragMiddleware) WrapModel(ctx context.Context, mb model.BaseChatModel, mc *adk.ModelContext) (model.BaseChatModel, error) {
	return mb, nil
}

// extractLastUserContent returns the Content of the last user message in
// the slice, or "" if there is none.
func extractLastUserContent(msgs []*schema.Message) string {
	for i := len(msgs) - 1; i >= 0; i-- {
		if msgs[i] == nil {
			continue
		}
		if msgs[i].Role == schema.User {
			return strings.TrimSpace(msgs[i].Content)
		}
	}
	return ""
}

// buildRetrievedContextSystemMessage formats the retrieved documents as
// a single "Retrieved context:\n- ..." system message.
func buildRetrievedContextSystemMessage(docs []*schema.Document) *schema.Message {
	if len(docs) == 0 {
		return nil
	}
	var b strings.Builder
	b.WriteString("Retrieved context:\n")
	for _, d := range docs {
		if d == nil {
			continue
		}
		b.WriteString("- ")
		b.WriteString(d.Content)
		b.WriteByte('\n')
	}
	return &schema.Message{Role: schema.System, Content: b.String()}
}
