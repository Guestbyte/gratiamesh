package agents

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"strings"

	"gratia/internal/guardrails"
	"gratia/internal/llmgateway"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"
)

func applyRequireRAGCitation(out *SupervisorOutput, require bool, toolExecs []ToolExecutionHit) {
	if out == nil || !require || out.GuardrailKind != "" {
		return
	}
	if out.Message != nil && guardrails.IsPolicyOrSecurityRefusal(out.Message.Content) {
		return
	}
	// require_citation: knowledge OR web OR successful memory/MCP tool grounding.
	hitCount := len(out.Citations)
	if hitCount == 0 {
		hitCount = len(out.KnowledgeHits)
	}
	if hitCount == 0 && toolExecsGroundCitation(toolExecs) {
		return
	}
	d := guardrails.CheckRequireRAGCitation(guardrails.CitationCheckInput{
		Require:    true,
		HitCount:   hitCount,
		MinSources: 1,
	})
	if d.Allow {
		return
	}
	guardrails.IncKindBlock(guardrails.KindRequireRAGCitation)
	out.GuardrailKind = guardrails.KindRequireRAGCitation
	out.ToolCalls = nil
	out.Message = &schema.Message{
		Role:    schema.Assistant,
		Content: guardrails.CitationRefusalMessage(d.Message),
	}
}

// toolExecsGroundCitation: memory_* or any non-knowledge tool with a non-empty
// result satisfies require_citation. (ToolExecMeta is set inside Tool.Run and
// does not always propagate to RecordToolExecution — do not rely on ToolType.)
func toolExecsGroundCitation(execs []ToolExecutionHit) bool {
	for _, e := range execs {
		name := strings.TrimSpace(e.Name)
		if name == "" {
			continue
		}
		if strings.HasPrefix(name, "memory_") {
			return true
		}
		if strings.HasPrefix(name, "search_knowledge") {
			continue // empty RAG must not bypass; KnowledgeHits/Citations do
		}
		res := strings.TrimSpace(e.Result)
		if res == "" || res == "[]" || res == "null" {
			continue
		}
		return true
	}
	return false
}

func applyOutputSchema(out *SupervisorOutput, schemaJSON []byte) {
	if out == nil {
		return
	}
	content := ""
	if out.Message != nil {
		content = out.Message.Content
	}
	d := guardrails.CheckOutputSchema(guardrails.OutputSchemaCheckInput{
		Schema:  schemaJSON,
		Content: content,
	})
	ok := d.SchemaOK && d.Allow
	out.SchemaOK = &ok
	if d.Allow {
		return
	}
	out.SchemaError = d.SchemaError
	guardrails.IncKindBlock(guardrails.KindOutputSchema)
	out.GuardrailKind = guardrails.KindOutputSchema
	out.ToolCalls = nil
	out.Message = &schema.Message{
		Role:    schema.Assistant,
		Content: d.Message,
	}
}

func (g *SupervisorGraph) effectiveRunBudget() *guardrails.RunBudget {
	b := g.config.RunBudget
	if b == nil && g.config.MaxToolIters > 0 {
		// Legacy MaxToolIters-only configs: treat as explicit tool-round cap.
		return &guardrails.RunBudget{MaxToolRounds: g.config.MaxToolIters, ToolRoundsSet: true}
	}
	if b != nil && !b.ToolRoundsSet && g.config.MaxToolIters > 0 {
		cp := *b
		cp.MaxToolRounds = g.config.MaxToolIters
		cp.ToolRoundsSet = true
		return &cp
	}
	return b
}

func usedTokensFromCtx(ctx context.Context) int64 {
	acc := llmgateway.UsageAccumulatorFromContext(ctx)
	if acc == nil {
		return 0
	}
	return int64(acc.PromptTokens) + int64(acc.CompletionTokens)
}

func guardrailStopOutput(kind string, d guardrails.Decision) *SupervisorOutput {
	guardrails.IncKindBlock(kind)
	msg := guardrails.FormatRunStopMessage(kind, d)
	return &SupervisorOutput{
		Message: &schema.Message{
			Role:    schema.Assistant,
			Content: msg,
		},
		GuardrailKind: kind,
	}
}

// IsContentFilterError reports whether an upstream LLM error is a provider
// safety/content-filter block (e.g. Azure OpenAI 400 content_filter /
// ResponsibleAIPolicyViolation), rather than an infrastructure failure.
func IsContentFilterError(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	for _, marker := range []string{
		"content_filter",
		"responsibleaipolicyviolation",
		"content_management_policy",
		"content management policy",
	} {
		if strings.Contains(msg, marker) {
			return true
		}
	}
	return strings.Contains(msg, "jailbreak") && strings.Contains(msg, "status 400")
}

func contentFilterStopOutput(agentID fmt.Stringer, err error) *SupervisorOutput {
	log.Printf("[agents/supervisor] upstream content_filter blocked prompt agent=%s: %v", agentID, err)
	return &SupervisorOutput{
		Message: &schema.Message{
			Role:    schema.Assistant,
			Content: guardrails.DefaultContentFilterMessage,
		},
		GuardrailKind: guardrails.KindContentFilter,
	}
}

// generateChecked runs one ChatModel.Generate after max_llm_calls / spend_cap checks.
// llmCalls is the number of Generate calls already completed before this one.
func (g *SupervisorGraph) generateChecked(ctx context.Context, msgs []*schema.Message, budget *guardrails.RunBudget, llmCalls int) (*schema.Message, *SupervisorOutput, error) {
	return g.generateCheckedWithModel(ctx, g.config.ChatModel, msgs, budget, llmCalls)
}

func (g *SupervisorGraph) generateCheckedWithModel(ctx context.Context, chatModel model.ToolCallingChatModel, msgs []*schema.Message, budget *guardrails.RunBudget, llmCalls int) (*schema.Message, *SupervisorOutput, error) {
	if d := guardrails.CheckMaxLLMCalls(budget, llmCalls); !d.Allow {
		return nil, guardrailStopOutput(guardrails.KindMaxRetries, d), nil
	}
	if d := guardrails.CheckSpendCap(budget, usedTokensFromCtx(ctx)); !d.Allow {
		return nil, guardrailStopOutput(guardrails.KindSpendCap, d), nil
	}
	if g.config.StreamEmit != nil {
		bufferForTools := g.shouldBufferStreamForProgress(chatModel)
		resp, err := g.generateStreamWithModel(ctx, chatModel, msgs, bufferForTools)
		if err != nil {
			if IsContentFilterError(err) {
				return nil, contentFilterStopOutput(g.config.AgentID, err), nil
			}
			return nil, nil, err
		}
		if d := guardrails.CheckSpendCap(budget, usedTokensFromCtx(ctx)); !d.Allow {
			return nil, guardrailStopOutput(guardrails.KindSpendCap, d), nil
		}
		return resp, nil, nil
	}
	resp, err := chatModel.Generate(ctx, msgs)
	if err != nil {
		if IsContentFilterError(err) {
			return nil, contentFilterStopOutput(g.config.AgentID, err), nil
		}
		return nil, nil, fmt.Errorf("model generate: %w", err)
	}
	if d := guardrails.CheckSpendCap(budget, usedTokensFromCtx(ctx)); !d.Allow {
		// Cap crossed by this call: keep a forced message (do not continue tool loop).
		return nil, guardrailStopOutput(guardrails.KindSpendCap, d), nil
	}
	return resp, nil, nil
}

func (g *SupervisorGraph) shouldBufferStreamForProgress(chatModel model.ToolCallingChatModel) bool {
	if g.config.ContextPolicy == nil || !g.config.ContextPolicy.ProgressEnabled() {
		return false
	}
	if len(g.config.Tools) == 0 && len(g.config.SubAgents) == 0 {
		return false
	}
	return chatModel == g.config.ChatModel
}

// generateStreamWithModel reads model deltas. When bufferForTools is true (progress
// narration enabled on a tool-capable round), text is buffered until EOF so preambles
// before tool calls never leak into the answer bubble; final answers (no tool calls)
// are flushed once EOF is reached.
func (g *SupervisorGraph) generateStreamWithModel(ctx context.Context, chatModel model.ToolCallingChatModel, msgs []*schema.Message, bufferForTools bool) (*schema.Message, error) {
	if chatModel == nil {
		return nil, fmt.Errorf("model stream: no chat model")
	}
	reader, err := chatModel.Stream(ctx, msgs)
	if err != nil {
		return nil, fmt.Errorf("model stream: %w", err)
	}
	if reader == nil {
		resp, genErr := chatModel.Generate(ctx, msgs)
		if genErr != nil {
			return nil, fmt.Errorf("model generate: %w", genErr)
		}
		return resp, nil
	}
	defer reader.Close()

	var content strings.Builder
	var tools []schema.ToolCall
	sawTool := false
	for {
		chunk, recvErr := reader.Recv()
		if recvErr != nil {
			if errors.Is(recvErr, io.EOF) {
				break
			}
			return nil, fmt.Errorf("model stream: %w", recvErr)
		}
		if chunk == nil {
			continue
		}
		if len(chunk.ToolCalls) > 0 {
			sawTool = true
			tools = chunk.ToolCalls
		}
		if chunk.Content == "" {
			continue
		}
		content.WriteString(chunk.Content)
		if !bufferForTools && !sawTool && g.config.StreamEmit != nil {
			g.config.StreamEmit(&schema.Message{Role: schema.Assistant, Content: chunk.Content})
		}
	}
	if bufferForTools && len(tools) == 0 && content.Len() > 0 && g.config.StreamEmit != nil {
		g.config.StreamEmit(&schema.Message{Role: schema.Assistant, Content: content.String()})
	}
	return &schema.Message{
		Role:      schema.Assistant,
		Content:   content.String(),
		ToolCalls: tools,
	}, nil
}
