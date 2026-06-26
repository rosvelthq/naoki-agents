package hatsu

import (
	"context"

	"naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/ports/output"
)

func (s *loopState) emitTurn(ctx context.Context, resp *output.LLMSendResponse, err error) {
	if s.events == nil || s.events.OnTurn == nil {
		return
	}
	s.events.OnTurn(ctx, agentloop.TurnEvent{
		Iteration: s.iterations,
		Response:  resp,
		Err:       err,
	})
}

func (s *loopState) emitToolCall(ctx context.Context, call output.LLMToolCall) {
	if s.events == nil || s.events.OnToolCall == nil {
		return
	}
	s.events.OnToolCall(ctx, agentloop.ToolCallEvent{
		Iteration: s.iterations,
		Call:      call,
		Tool:      s.tools[call.Name],
	})
}

func (s *loopState) emitToolResult(ctx context.Context, call output.LLMToolCall, out agentloop.ToolOutput, err error) {
	if s.events == nil || s.events.OnToolResult == nil {
		return
	}
	s.events.OnToolResult(ctx, agentloop.ToolResultEvent{
		Iteration: s.iterations,
		Call:      call,
		Tool:      s.tools[call.Name],
		Output:    out,
		Err:       err,
	})
}

func (s *loopState) emitAppend(ctx context.Context, msg output.LLMMessage) error {
	if s.events == nil || s.events.OnConversationAppend == nil {
		return nil
	}
	if err := s.events.OnConversationAppend(ctx, msg); err != nil {
		s.messages = s.messages[:len(s.messages)-1]
		return err
	}
	return nil
}
