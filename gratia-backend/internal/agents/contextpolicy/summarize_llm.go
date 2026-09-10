package contextpolicy

import (
	"context"
	"fmt"
	"strings"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"
)

const llmSummarySystemPrompt = `Summarize the following conversation turns for assistant context.
Preserve facts, entity names, IDs, decisions, tool names used, and pending tasks.
Be concise (bullet points). Do not invent information.`

// ApplyHistoryLLM keeps recent turns and replaces older ones with an LLM summary.
// Falls back to extractive summary when summarize fails.
func ApplyHistoryLLM(ctx context.Context, msgs []*schema.Message, p *Policy, summarize func(context.Context, []*schema.Message) (string, error)) ([]*schema.Message, error) {
	if p == nil || p.SummarizeWhenMessagesGt <= 0 || len(msgs) <= p.SummarizeWhenMessagesGt {
		return msgs, nil
	}
	keep := p.KeepRecentMessages
	if keep <= 0 {
		keep = 12
	}
	if keep >= len(msgs) {
		return msgs, nil
	}
	old := msgs[:len(msgs)-keep]
	recent := msgs[len(msgs)-keep:]
	summary, err := summarize(ctx, old)
	if err != nil || strings.TrimSpace(summary) == "" {
		summary = ExtractiveSummary(old)
	}
	out := make([]*schema.Message, 0, 1+len(recent))
	out = append(out, &schema.Message{
		Role:    schema.System,
		Content: "Session summary (older turns compacted):\n" + summary,
	})
	out = append(out, recent...)
	return out, nil
}

// SummarizeMessagesLLM calls the agent chat model to summarize old turns.
func SummarizeMessagesLLM(ctx context.Context, gen model.BaseChatModel, msgs []*schema.Message) (string, error) {
	if gen == nil {
		return "", fmt.Errorf("chat model required")
	}
	draft := ExtractiveSummary(msgs)
	if strings.TrimSpace(draft) == "" {
		return "", fmt.Errorf("no content to summarize")
	}
	resp, err := gen.Generate(ctx, []*schema.Message{
		{Role: schema.System, Content: llmSummarySystemPrompt},
		{Role: schema.User, Content: draft},
	})
	if err != nil {
		return "", err
	}
	if resp == nil || strings.TrimSpace(resp.Content) == "" {
		return "", fmt.Errorf("empty summary from model")
	}
	return strings.TrimSpace(resp.Content), nil
}
