package agentloop

import (
	"context"

	agentloopsvc "naokiagents/service/core/application/services/agentloop"
)

// MergeRunEvents chains hooks in order (first part runs before later parts).
// Returns nil when every part is empty.
func MergeRunEvents(parts ...agentloopsvc.RunEvents) *agentloopsvc.RunEvents {
	var active []agentloopsvc.RunEvents
	for _, p := range parts {
		if !runEventsEmpty(p) {
			active = append(active, p)
		}
	}
	if len(active) == 0 {
		return nil
	}
	if len(active) == 1 {
		out := active[0]
		return &out
	}

	out := agentloopsvc.RunEvents{
		OnTurn:       chainTurn(active),
		OnToolCall:   chainToolCall(active),
		OnToolResult: chainToolResult(active),
		OnFinished:   chainFinished(active),
	}
	return &out
}

func chainTurn(parts []agentloopsvc.RunEvents) func(context.Context, agentloopsvc.TurnEvent) {
	var fns []func(context.Context, agentloopsvc.TurnEvent)
	for _, p := range parts {
		if p.OnTurn != nil {
			fns = append(fns, p.OnTurn)
		}
	}
	if len(fns) == 0 {
		return nil
	}
	return func(ctx context.Context, ev agentloopsvc.TurnEvent) {
		for _, fn := range fns {
			fn(ctx, ev)
		}
	}
}

func chainToolCall(parts []agentloopsvc.RunEvents) func(context.Context, agentloopsvc.ToolCallEvent) {
	var fns []func(context.Context, agentloopsvc.ToolCallEvent)
	for _, p := range parts {
		if p.OnToolCall != nil {
			fns = append(fns, p.OnToolCall)
		}
	}
	if len(fns) == 0 {
		return nil
	}
	return func(ctx context.Context, ev agentloopsvc.ToolCallEvent) {
		for _, fn := range fns {
			fn(ctx, ev)
		}
	}
}

func chainToolResult(parts []agentloopsvc.RunEvents) func(context.Context, agentloopsvc.ToolResultEvent) {
	var fns []func(context.Context, agentloopsvc.ToolResultEvent)
	for _, p := range parts {
		if p.OnToolResult != nil {
			fns = append(fns, p.OnToolResult)
		}
	}
	if len(fns) == 0 {
		return nil
	}
	return func(ctx context.Context, ev agentloopsvc.ToolResultEvent) {
		for _, fn := range fns {
			fn(ctx, ev)
		}
	}
}

func chainFinished(parts []agentloopsvc.RunEvents) func(context.Context, agentloopsvc.RunResult) {
	var fns []func(context.Context, agentloopsvc.RunResult)
	for _, p := range parts {
		if p.OnFinished != nil {
			fns = append(fns, p.OnFinished)
		}
	}
	if len(fns) == 0 {
		return nil
	}
	return func(ctx context.Context, result agentloopsvc.RunResult) {
		for _, fn := range fns {
			fn(ctx, result)
		}
	}
}

func runEventsEmpty(ev agentloopsvc.RunEvents) bool {
	return ev.OnTurn == nil &&
		ev.OnToolCall == nil &&
		ev.OnToolResult == nil &&
		ev.OnFinished == nil
}
