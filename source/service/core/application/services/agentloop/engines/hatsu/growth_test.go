package hatsu

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"

	"naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/ports/output"
)

// measuringAgent records the conversation size handed to it on every call —
// the payload that actually crosses the wire to the provider.
type measuringAgent struct {
	bytesPerCall []int
	turns        int
	toolName     string
	payload      string
}

func (a *measuringAgent) SendMessage(_ context.Context, msgs []output.LLMMessage,
	_ []output.ToolSchema, _ output.LLMSendOptions,
) (output.LLMSendResponse, error) {
	total := 0
	for _, m := range msgs {
		total += len(m.Content) + len(m.ReasoningContent)
	}
	a.bytesPerCall = append(a.bytesPerCall, total)

	a.turns--
	if a.turns <= 0 {
		return output.LLMSendResponse{Content: "done", FinishReason: output.FinishStop}, nil
	}
	// A distinct path per call: same arguments every turn reads as spinning to
	// the stall detector and the run aborts before the payload grows.
	n := len(a.bytesPerCall)
	return output.LLMSendResponse{
		ToolCalls: []output.LLMToolCall{{
			ID: fmt.Sprintf("c%d", n), Name: a.toolName,
			Arguments: json.RawMessage(fmt.Sprintf(`{"path":"src/file-%d.ts"}`, n)),
		}},
		FinishReason: output.FinishToolUse,
	}, nil
}

func (a *measuringAgent) ModelLimits(string) output.ModelLimits { return output.ModelLimits{} }
func (a *measuringAgent) Complete(context.Context, []output.LLMMessage, output.LLMCompleteOptions) (output.LLMCompleteResult, error) {
	return output.LLMCompleteResult{}, nil
}

// runGrowth drives `turns` iterations where every tool result is `payload`,
// and reports the bytes sent on each call.
func runGrowth(t *testing.T, threshold, turns int, payload string) []int {
	t.Helper()
	agent := &measuringAgent{turns: turns, toolName: "read_file", payload: payload}
	tool := &fakeTool{name: "read_file", exec: func(context.Context, output.LLMToolCall) (agentloop.ToolOutput, error) {
		return agentloop.ToolOutput{Content: payload}, nil
	}}
	cfg := Config{MaxIterations: turns + 2, CompactionThresholdBytes: threshold}
	if _, err := New(cfg, nil).Run(context.Background(), newRunInput(agent, tool)); err != nil {
		t.Fatalf("Run: %v", err)
	}
	return agent.bytesPerCall
}

// The conversation is resent whole on every iteration, so with compaction off
// the payload the provider receives grows without bound — the later turns of a
// long run are slow because of what we send, not what the model is.
//
// This is the measurement behind turning compaction on for the interactive
// paths: same work, same number of turns, far fewer bytes on the wire.
func TestConversationGrowth_CompactionBoundsWhatWeSend(t *testing.T) {
	// KeepRecentToolResults defaults to 8, so nothing is elided until the ninth
	// tool result exists: the run has to be longer than that window to measure.
	const turns = 24
	payload := string(make([]byte, 8_000)) // one fat tool result per turn

	off := runGrowth(t, 0, turns, payload)
	on := runGrowth(t, 30_000, turns, payload)

	if len(off) != len(on) {
		t.Fatalf("different turn counts: off=%d on=%d", len(off), len(on))
	}
	lastOff, lastOn := off[len(off)-1], on[len(on)-1]

	t.Logf("sin compactar: primera=%dB  ultima=%dB  (x%.1f)", off[0], lastOff, float64(lastOff)/float64(max(off[0], 1)))
	t.Logf("compactando:   primera=%dB  ultima=%dB  (x%.1f)", on[0], lastOn, float64(lastOn)/float64(max(on[0], 1)))
	t.Logf("ultima llamada: %dB -> %dB  (%.0f%% menos)", lastOff, lastOn, 100*(1-float64(lastOn)/float64(lastOff)))

	// Without compaction the payload has to keep climbing turn over turn.
	for i := 1; i < len(off); i++ {
		if off[i] < off[i-1] {
			t.Fatalf("sin compactar la carga bajo en la iteracion %d: %d -> %d", i, off[i-1], off[i])
		}
	}
	// With compaction the last call must be materially smaller. Anything under
	// a clear margin means the threshold never engaged and the fix is inert.
	if lastOn >= lastOff/2 {
		t.Errorf("compactar no acoto la carga: ultima sin=%dB con=%dB", lastOff, lastOn)
	}
	// The point is not a constant payload — compaction keeps the 8 most recent
	// tool results whole, so it settles near keep x payload. The point is that
	// it stops growing: once the window is full, later turns add nothing, while
	// the uncompacted run keeps climbing by a full payload each time.
	tailOff := off[len(off)-1] - off[len(off)-4]
	tailOn := on[len(on)-1] - on[len(on)-4]
	t.Logf("crecimiento en las ultimas 3 vueltas: sin=%dB  con=%dB", tailOff, tailOn)
	if tailOn >= tailOff/2 {
		t.Errorf("compactada sigue creciendo igual de rapido: sin=%dB con=%dB", tailOff, tailOn)
	}
}

// Compaction must not cost turns: it elides old tool-result bodies, it does not
// drop messages, so the agent still reaches the same end.
func TestCompaction_DoesNotChangeTheRunsShape(t *testing.T) {
	const turns = 24
	payload := string(make([]byte, 8_000))
	off := runGrowth(t, 0, turns, payload)
	on := runGrowth(t, 30_000, turns, payload)
	if len(off) != turns || len(on) != turns {
		t.Fatalf("llamadas: sin=%d con=%d, esperaba %d en ambas", len(off), len(on), turns)
	}
}
