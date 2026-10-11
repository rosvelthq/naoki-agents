package hatsu

import (
	"context"

	"naokiagents/platform/llm"
	"naokiagents/services/agentruntime"
)

func (s *loopState) emitTurn(ctx context.Context, resp *llm.SendResponse, err error) {
	if s.events == nil || s.events.OnTurn == nil {
		return
	}
	s.events.OnTurn(ctx, agentruntime.TurnEvent{
		Iteration: s.iterations,
		Response:  resp,
		Err:       err,
	})
}

func (s *loopState) emitToolCall(ctx context.Context, call llm.ToolCall) {
	if s.events == nil || s.events.OnToolCall == nil {
		return
	}
	s.events.OnToolCall(ctx, agentruntime.ToolCallEvent{
		Iteration: s.iterations,
		Call:      call,
		Tool:      s.tools[call.Name],
	})
}

func (s *loopState) emitToolResult(ctx context.Context, call llm.ToolCall, out agentruntime.ToolOutput, err error) {
	if s.events == nil || s.events.OnToolResult == nil {
		return
	}
	s.events.OnToolResult(ctx, agentruntime.ToolResultEvent{
		Iteration: s.iterations,
		Call:      call,
		Tool:      s.tools[call.Name],
		Output:    out,
		Err:       err,
	})
}

func (s *loopState) emitAppend(ctx context.Context, msg llm.Message) error {
	if s.events == nil || s.events.OnConversationAppend == nil {
		return nil
	}
	if err := s.events.OnConversationAppend(ctx, msg); err != nil {
		s.messages = s.messages[:len(s.messages)-1]
		return err
	}
	return nil
}
