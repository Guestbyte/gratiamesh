package contextpolicy

import (
	"context"
	"fmt"

	"gratia/internal/agents/memory"

	"github.com/cloudwego/eino/schema"
	"github.com/google/uuid"
)

// CompactSessionResult is returned after manual session compaction.
type CompactSessionResult struct {
	Compacted    bool `json:"compacted"`
	MessageCount int  `json:"messageCount"`
	KeepRecent   int  `json:"keepRecent"`
}

// CompactSession appends an extractive summary when the session exceeds keepRecent.
func CompactSession(ctx context.Context, store memory.Store, sessionID uuid.UUID, keepRecent int) (*CompactSessionResult, error) {
	if store == nil {
		return nil, fmt.Errorf("message store required")
	}
	if keepRecent <= 0 {
		keepRecent = 12
	}
	msgs, err := store.GetMessages(ctx, sessionID, 500)
	if err != nil {
		return nil, fmt.Errorf("load messages: %w", err)
	}
	res := &CompactSessionResult{
		MessageCount: len(msgs),
		KeepRecent:   keepRecent,
	}
	if len(msgs) <= keepRecent {
		return res, nil
	}
	pol := &Policy{
		SummarizeWhenMessagesGt: 1,
		KeepRecentMessages:      keepRecent,
	}
	compacted := ApplyHistory(msgs, pol)
	if len(compacted) == 0 || compacted[0] == nil {
		return nil, fmt.Errorf("compact produced empty summary")
	}
	if err := store.Append(ctx, sessionID, compacted[0]); err != nil {
		return nil, fmt.Errorf("append summary: %w", err)
	}
	res.Compacted = true
	return res, nil
}

// CapRAGContextWithMetric truncates RAG text and reports when capped.
func CapRAGContextWithMetric(ctxText string, maxChars int, onTruncated func()) string {
	if maxChars <= 0 {
		return ctxText
	}
	before := len([]rune(ctxText))
	out := CapRAGContext(ctxText, maxChars)
	if onTruncated != nil && len([]rune(out)) < before {
		onTruncated()
	}
	return out
}

// TruncateToolResultWithMetric caps a tool body and reports when truncated.
func TruncateToolResultWithMetric(content string, maxChars int, onTruncated func()) string {
	if maxChars <= 0 {
		return content
	}
	before := len([]rune(content))
	out := TruncateToolResult(content, maxChars)
	if onTruncated != nil && len([]rune(out)) < before {
		onTruncated()
	}
	return out
}

// PruneOldToolResultsWithMetric prunes tool rounds and reports when anything changed.
func PruneOldToolResultsWithMetric(history []*schema.Message, keepRounds int, onPruned func()) []*schema.Message {
	out := PruneOldToolResults(history, keepRounds)
	if onPruned != nil && toolBodiesChanged(history, out) {
		onPruned()
	}
	return out
}

func toolBodiesChanged(before, after []*schema.Message) bool {
	if len(before) != len(after) {
		return true
	}
	for i := range before {
		if before[i] == nil || after[i] == nil {
			continue
		}
		if before[i].Role == schema.Tool && before[i].Content != after[i].Content {
			return true
		}
	}
	return false
}
