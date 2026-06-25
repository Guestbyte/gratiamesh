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
// message (with any tool calls) in a Result that mirrors what the legacy
// SupervisorGraph produced.
func runADKAgent(ctx context.Context, agent adk.Agent, initialMessages []*schema.Message) (Result, error) {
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
	)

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
		}
	}

	if finishErr != nil {
		return Result{Message: finalMsg, ToolCalls: toolCalls, CalledAgent: calledTool}, finishErr
	}

	if finalMsg == nil && len(toolCalls) == 0 {
		return Result{}, ErrEmptyCompletion
	}

	res := Result{
		Message:   finalMsg,
		ToolCalls: toolCalls,
	}
	if lastNonTool != nil {
		res.Message = lastNonTool
	}
	return res, nil
}
