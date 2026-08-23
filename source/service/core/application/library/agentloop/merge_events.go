package agentloop

import (
	"context"

	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/ports/output"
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
		OnConversationAppend: chainConversationAppend(active),
		OnContentDelta:       chainContentDelta(active),
		OnTurn:               chainTurn(active),
		OnToolCallAnnounced:  chainToolCallAnnounced(active),
		OnToolCall:           chainToolCall(active),
		OnToolResult:         chainToolResult(active),
		OnFinished:           chainFinished(active),
	}
	return &out
}

func chainConversationAppend(parts []agentloopsvc.RunEvents) func(context.Context, output.LLMMessage) error {
	var fns []func(context.Context, output.LLMMessage) error
	for _, p := range parts {
		if p.OnConversationAppend != nil {
			fns = append(fns, p.OnConversationAppend)
		}
	}
	if len(fns) == 0 {
		return nil
	}
	return func(ctx context.Context, msg output.LLMMessage) error {
		for _, fn := range fns {
			if err := fn(ctx, msg); err != nil {
				return err
			}
		}
		return nil
	}
}

func chainContentDelta(parts []agentloopsvc.RunEvents) func(context.Context, string) {
	var fns []func(context.Context, string)
	for _, p := range parts {
		if p.OnContentDelta != nil {
			fns = append(fns, p.OnContentDelta)
		}
	}
	if len(fns) == 0 {
		return nil
	}
	return func(ctx context.Context, delta string) {
		for _, fn := range fns {
			fn(ctx, delta)
		}
	}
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

func chainToolCallAnnounced(parts []agentloopsvc.RunEvents) func(context.Context, string, string) {
	var fns []func(context.Context, string, string)
	for _, p := range parts {
		if p.OnToolCallAnnounced != nil {
			fns = append(fns, p.OnToolCallAnnounced)
		}
	}
	if len(fns) == 0 {
		return nil
	}
	return func(ctx context.Context, callID, name string) {
		for _, fn := range fns {
			fn(ctx, callID, name)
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
	return ev.OnConversationAppend == nil &&
		ev.OnContentDelta == nil &&
		ev.OnTurn == nil &&
		ev.OnToolCallAnnounced == nil &&
		ev.OnToolCall == nil &&
		ev.OnToolResult == nil &&
		ev.OnFinished == nil
}
