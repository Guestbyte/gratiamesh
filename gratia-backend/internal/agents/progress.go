package agents

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"gratia/internal/agents/contextpolicy"
	"gratia/internal/runstep"

	"github.com/cloudwego/eino/schema"
)

type progressTrackerKey struct{}

type progressTracker struct {
	mu         sync.Mutex
	mode       string
	style      string
	minDelay   time.Duration
	maxUpdates int
	toolNames  []string
	emitted    int
	lastEmit   time.Time
	lastLabel  string
}

func withProgressTracker(ctx context.Context, pol *contextpolicy.Policy, tools []Tool, subAgents map[string]*SubAgent) context.Context {
	if pol == nil || !pol.ProgressEnabled() {
		return ctx
	}
	names := make([]string, 0, len(tools)+len(subAgents))
	for _, t := range tools {
		if t.Name != "" {
			names = append(names, t.Name)
		}
	}
	for name := range subAgents {
		if name != "" {
			names = append(names, name)
		}
	}
	return context.WithValue(ctx, progressTrackerKey{}, &progressTracker{
		mode:       pol.ProgressMode(),
		style:      pol.ProgressStyle(),
		minDelay:   pol.ProgressMinDelay(),
		maxUpdates: pol.ProgressMaxUpdates(),
		toolNames:  names,
	})
}

func progressTrackerFromContext(ctx context.Context) *progressTracker {
	tr, _ := ctx.Value(progressTrackerKey{}).(*progressTracker)
	return tr
}

func (tr *progressTracker) emit(ctx context.Context, label string) bool {
	label = strings.TrimSpace(label)
	if label == "" {
		return false
	}
	tr.mu.Lock()
	defer tr.mu.Unlock()
	if tr.emitted >= tr.maxUpdates {
		return false
	}
	if label == tr.lastLabel {
		return false
	}
	if tr.emitted > 0 && tr.minDelay > 0 && time.Since(tr.lastEmit) < tr.minDelay {
		return false
	}
	tr.emitted++
	tr.lastEmit = time.Now()
	tr.lastLabel = label
	id := fmt.Sprintf("progress:%d", tr.emitted)
	style := tr.style
	runstep.Emit(ctx, runstep.Step{
		Kind:   runstep.KindProgress,
		Status: "done",
		ID:     id,
		Label:  label,
		Style:  style,
	})
	return true
}

func (g *SupervisorGraph) emitRoundProgress(ctx context.Context, resp *schema.Message) {
	if resp == nil || len(resp.ToolCalls) == 0 {
		return
	}
	tr := progressTrackerFromContext(ctx)
	if tr == nil {
		return
	}
	if tr.mode == contextpolicy.ProgressModeConversational && strings.TrimSpace(resp.Content) != "" {
		if clean := runstep.SanitizeProgress(resp.Content, tr.toolNames); clean != "" {
			if tr.emit(ctx, clean) {
				return
			}
			// If throttled/capped/duplicate, do not fall back to a generic label.
			return
		}
	}
	tc := resp.ToolCalls[0]
	toolName := tc.Function.Name
	delegateName := ""
	if sub, ok := g.config.SubAgents[toolName]; ok && sub != nil {
		delegateName = strings.TrimSpace(sub.Name)
		if delegateName == "" {
			delegateName = sub.Indicator
		}
	}
	label := runstep.FallbackProgressLabel(runstep.Locale(ctx), toolName, delegateName)
	tr.emit(ctx, label)
}
