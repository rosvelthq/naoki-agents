package agentruntime

import (
	"context"
	"naokiagents/platform/llm"
)

// MergeEvents chains hooks in order. PullInboundMessages concatenates results;
// ShouldStop stops on the first true response and returns the first error.
func MergeEvents(parts ...RunEvents) *RunEvents {
	var active []RunEvents
	for _, p := range parts {
		if !eventsEmpty(p) {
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
	out := RunEvents{}
	out.OnConversationAppend = func(ctx context.Context, m llm.Message) error {
		for _, p := range active {
			if p.OnConversationAppend != nil {
				if err := p.OnConversationAppend(ctx, m); err != nil {
					return err
				}
			}
		}
		return nil
	}
	out.OnContentDelta = func(ctx context.Context, d string) {
		for _, p := range active {
			if p.OnContentDelta != nil {
				p.OnContentDelta(ctx, d)
			}
		}
	}
	out.OnTurn = func(ctx context.Context, e TurnEvent) {
		for _, p := range active {
			if p.OnTurn != nil {
				p.OnTurn(ctx, e)
			}
		}
	}
	out.OnToolCallAnnounced = func(ctx context.Context, id, n string) {
		for _, p := range active {
			if p.OnToolCallAnnounced != nil {
				p.OnToolCallAnnounced(ctx, id, n)
			}
		}
	}
	out.OnToolCall = func(ctx context.Context, e ToolCallEvent) {
		for _, p := range active {
			if p.OnToolCall != nil {
				p.OnToolCall(ctx, e)
			}
		}
	}
	out.OnToolResult = func(ctx context.Context, e ToolResultEvent) {
		for _, p := range active {
			if p.OnToolResult != nil {
				p.OnToolResult(ctx, e)
			}
		}
	}
	out.OnFinished = func(ctx context.Context, r Result) {
		for _, p := range active {
			if p.OnFinished != nil {
				p.OnFinished(ctx, r)
			}
		}
	}
	out.PullInboundMessages = func(ctx context.Context) ([]llm.Message, error) {
		var all []llm.Message
		for _, p := range active {
			if p.PullInboundMessages != nil {
				m, err := p.PullInboundMessages(ctx)
				if err != nil {
					return nil, err
				}
				all = append(all, m...)
			}
		}
		return all, nil
	}
	out.ShouldStop = func(ctx context.Context) (bool, error) {
		for _, p := range active {
			if p.ShouldStop != nil {
				stop, err := p.ShouldStop(ctx)
				if err != nil {
					return false, err
				}
				if stop {
					return true, nil
				}
			}
		}
		return false, nil
	}
	return &out
}
func eventsEmpty(e RunEvents) bool {
	return e.OnConversationAppend == nil && e.OnContentDelta == nil && e.OnTurn == nil && e.OnToolCallAnnounced == nil && e.OnToolCall == nil && e.OnToolResult == nil && e.OnFinished == nil && e.PullInboundMessages == nil && e.ShouldStop == nil
}
