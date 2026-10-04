package sessions

import (
	"encoding/json"
	"reflect"
	"testing"

	sendlib "naokiagents/service/core/application/usecases/tickets/capabilities/sessions/library"
)

// The /v1 clients already installed parse these frames (CONTRACT §13.1). The
// extension is additive only: every key a frame had keeps its value, and the
// only new keys are turn_id, message_id and preview.
var additiveKeys = map[string]bool{"turn_id": true, "message_id": true, "preview": true}

func assertAdditive(t *testing.T, ev sendlib.StreamEvent, wantName string, old map[string]any) {
	t.Helper()
	name, data, err := sseEventData(ev)
	if err != nil {
		t.Fatalf("%s: %v", wantName, err)
	}
	if name != wantName {
		t.Fatalf("frame = %q, want %q (renaming a frame breaks /v1 clients)", name, wantName)
	}
	for k, v := range old {
		if got, ok := data[k]; !ok || !reflect.DeepEqual(got, v) {
			t.Fatalf("%s.%s = %#v (present %v), want %#v", name, k, got, ok, v)
		}
	}
	for k := range data {
		if _, ok := old[k]; !ok && !additiveKeys[k] {
			t.Fatalf("%s gained %q, which is not an additive key", name, k)
		}
	}
	if ev.TurnID != "" && data["turn_id"] != ev.TurnID {
		t.Fatalf("%s.turn_id = %v, want %s", name, data["turn_id"], ev.TurnID)
	}
}

func TestSSECompat_V1FramesOnlyGainKeys(t *testing.T) {
	turn, msg := "turn-1", "msg-1"
	args := json.RawMessage(`{"path":"a.go"}`)
	cases := []struct {
		name string
		ev   sendlib.StreamEvent
		old  func(sendlib.StreamEvent) map[string]any
	}{
		{"text_delta", sendlib.StreamEvent{Kind: sendlib.EventTextDelta, TurnID: turn, MessageID: msg, Delta: "hel"},
			func(e sendlib.StreamEvent) map[string]any { return map[string]any{"delta": e.Delta} }},
		{"tool_call_started", sendlib.StreamEvent{Kind: sendlib.EventToolCallStarted, TurnID: turn, MessageID: msg,
			ToolCallStarted: sendlib.ToolCallStartedPayload{CallID: "c1", Name: "read_file", Args: args, Preview: "read a.go"}},
			func(e sendlib.StreamEvent) map[string]any {
				return map[string]any{"call_id": e.ToolCallStarted.CallID, "name": e.ToolCallStarted.Name, "args": e.ToolCallStarted.Args}
			}},
		{"tool_call_finished", sendlib.StreamEvent{Kind: sendlib.EventToolCallFinished, TurnID: turn, MessageID: msg,
			ToolCallFinished: sendlib.ToolCallFinishedPayload{CallID: "c1", Status: "ok", Preview: "done"}},
			func(e sendlib.StreamEvent) map[string]any {
				return map[string]any{"call_id": e.ToolCallFinished.CallID, "status": e.ToolCallFinished.Status, "preview": e.ToolCallFinished.Preview}
			}},
		{"error", sendlib.StreamEvent{Kind: sendlib.EventError, TurnID: turn, Error: sendlib.ErrorPayload{Code: "error", Message: "boom"}},
			func(e sendlib.StreamEvent) map[string]any {
				return map[string]any{"code": e.Error.Code, "message": e.Error.Message}
			}},
		{"done", sendlib.StreamEvent{Kind: sendlib.EventDone, TurnID: turn, Done: sendlib.DonePayload{StopReason: "DONE", Tokens: 5, CreditsScaled: 2, CreditsScaleFactor: 10, TurnCount: 4, PlateTokens: 9, PlateCreditsScaled: 3}},
			func(e sendlib.StreamEvent) map[string]any {
				return map[string]any{"stop_reason": e.Done.StopReason, "tokens": e.Done.Tokens, "credits_scaled": e.Done.CreditsScaled,
					"credits_scale_factor": e.Done.CreditsScaleFactor, "turn_count": e.Done.TurnCount, "plate_tokens": e.Done.PlateTokens, "plate_credits_scaled": e.Done.PlateCreditsScaled}
			}},
		{"environment_booting", sendlib.StreamEvent{Kind: sendlib.EventEnvironmentBooting, TurnID: turn,
			EnvironmentBooting: sendlib.EnvironmentPayload{EnvironmentID: "env-1", TicketID: "t-1", Message: "booting"}},
			func(e sendlib.StreamEvent) map[string]any {
				return map[string]any{"environment_id": e.EnvironmentBooting.EnvironmentID, "ticket_id": e.EnvironmentBooting.TicketID, "message": e.EnvironmentBooting.Message}
			}},
		{"environment_ready", sendlib.StreamEvent{Kind: sendlib.EventEnvironmentReady, TurnID: turn,
			EnvironmentReady: sendlib.EnvironmentReadyPayload{EnvironmentID: "env-1", Endpoints: []map[string]any{{"port": 3000}}}},
			func(e sendlib.StreamEvent) map[string]any {
				return map[string]any{"environment_id": e.EnvironmentReady.EnvironmentID, "endpoints": e.EnvironmentReady.Endpoints}
			}},
		{"environment_failed", sendlib.StreamEvent{Kind: sendlib.EventEnvironmentFailed, TurnID: turn,
			EnvironmentFailed: sendlib.EnvironmentFailedPayload{Code: "boot", Message: "no"}},
			func(e sendlib.StreamEvent) map[string]any {
				return map[string]any{"code": e.EnvironmentFailed.Code, "message": e.EnvironmentFailed.Message}
			}},
		{"environment_sleeping", sendlib.StreamEvent{Kind: sendlib.EventEnvironmentSleeping, TurnID: turn,
			EnvironmentSleeping: sendlib.EnvironmentSleepingPayload{Message: "zz"}},
			func(e sendlib.StreamEvent) map[string]any {
				return map[string]any{"message": e.EnvironmentSleeping.Message}
			}},
		{"session_summary_updated", sendlib.StreamEvent{Kind: sendlib.EventSessionSummaryUpdated, TurnID: turn,
			SessionSummaryUpdated: sendlib.SessionSummaryPayload{Name: "n", Description: "d"}},
			func(e sendlib.StreamEvent) map[string]any {
				return map[string]any{"name": e.SessionSummaryUpdated.Name, "description": e.SessionSummaryUpdated.Description}
			}},
		// inbound_injected already had message_id (the inbound's row): it must
		// keep that value, not the frame's.
		{"inbound_injected", sendlib.StreamEvent{Kind: sendlib.EventInboundInjected, TurnID: turn, MessageID: "frame-msg",
			InboundInjected: sendlib.InboundInjectedPayload{InboundID: "in-1", MessageID: "row-1", Content: "hey", Delivery: "next_iteration"}},
			func(e sendlib.StreamEvent) map[string]any {
				return map[string]any{"inbound_id": e.InboundInjected.InboundID, "message_id": e.InboundInjected.MessageID,
					"content": e.InboundInjected.Content, "delivery": e.InboundInjected.Delivery}
			}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) { assertAdditive(t, c.ev, c.name, c.old(c.ev)) })
	}
}

func TestSSECompat_NewFrames(t *testing.T) {
	name, data, err := sseEventData(sendlib.StreamEvent{Kind: sendlib.EventMessageCommitted, TurnID: "turn-1", MessageID: "msg-1", Position: 7})
	if err != nil || name != "message_committed" || data["message_id"] != "msg-1" || data["position"] != int64(7) || data["turn_id"] != "turn-1" {
		t.Fatalf("message_committed = %q %v %v", name, data, err)
	}
	name, data, err = sseEventData(sendlib.StreamEvent{Kind: sendlib.EventTurnEnded, TurnID: "turn-1",
		TurnEnded: sendlib.TurnEndedPayload{Status: "interrupted", StopReason: "INTERRUPTED"}})
	if err != nil || name != "turn_ended" || data["status"] != "interrupted" || data["stop_reason"] != "INTERRUPTED" || data["turn_id"] != "turn-1" {
		t.Fatalf("turn_ended = %q %v %v", name, data, err)
	}
	name, data, err = sseEventData(sendlib.StreamEvent{Kind: sendlib.EventStreamEnd})
	if err != nil || name != "stream_end" || len(data) != 0 {
		t.Fatalf("stream_end = %q %v %v, want an empty frame", name, data, err)
	}
}
