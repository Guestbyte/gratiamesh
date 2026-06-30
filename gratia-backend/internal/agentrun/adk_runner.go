package agentrun

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/cloudwego/eino/adk"
	"github.com/cloudwego/eino/schema"
)

// runADKAgent executes a pre-built ADK Agent using adk.NewRunner + Runner.Run,
// draining the AsyncIterator event stream and returning the final assistant
// message. When opts.Stream is true and opts.Emit is set, assistant text
// deltas are forwarded to the client as they arrive (leaf streaming).
func runADKAgent(ctx context.Context, agent adk.Agent, initialMessages []*schema.Message, opts Options) (Result, error) {
	if agent == nil {
		return Result{}, errors.New("agentrun: runADKAgent requires non-nil agent")
	}

	runner := adk.NewRunner(ctx, adk.RunnerConfig{Agent: agent})
	iter := runner.Run(ctx, initialMessages)

	var (
		finalMsg    *schema.Message
		toolCalls   []schema.ToolCall
		calledTool  string
		finishErr   error
		lastNonTool *schema.Message
		streamed    bool
		lastEmitted string
	)

	emitDelta := func(content string) {
		if !opts.Stream || opts.Emit == nil {
			return
		}
		content = strings.TrimSpace(content)
		if content == "" {
			return
		}
		delta := content
		if strings.HasPrefix(content, lastEmitted) {
			delta = content[len(lastEmitted):]
		}
		if delta == "" {
			return
		}
		opts.Emit(&schema.Message{Role: schema.Assistant, Content: delta})
		lastEmitted = content
		streamed = true
	}

	for {
		event, ok := iter.Next()
		if !ok {
			break
		}
		if event == nil {
			continue
		}
		if event.Err != nil {
			finishErr = fmt.Errorf("adk runner: %w", event.Err)
			break
		}

		msg, _, mErr := adk.GetMessage(event)
		if mErr != nil {
			finishErr = fmt.Errorf("adk runner: extract message: %w", mErr)
			break
		}
		if msg == nil {
			continue
		}

		if len(msg.ToolCalls) > 0 {
			toolCalls = msg.ToolCalls
			calledTool = msg.ToolCalls[0].Function.Name
			finalMsg = msg
			continue
		}

		if msg.Role == schema.Assistant && strings.TrimSpace(msg.Content) != "" {
			finalMsg = msg
			lastNonTool = msg
			emitDelta(msg.Content)
		}
	}

	if finishErr != nil {
		return Result{
			Message:   finalMsg,
			ToolCalls: toolCalls,
			CalledAgent: calledTool,
			Streamed:  streamed,
		}, finishErr
	}

	if finalMsg == nil && len(toolCalls) == 0 {
		return Result{}, ErrEmptyCompletion
	}

	res := Result{
		Message:   finalMsg,
		ToolCalls: toolCalls,
		Streamed:  streamed,
	}
	if lastNonTool != nil {
		res.Message = lastNonTool
	}
	return res, nil
}
