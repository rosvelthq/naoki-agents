package agentic

import (
	"encoding/json"
	"fmt"
	"net/http"

	sendlib "naokiagents/service/core/application/usecases/tickets/capabilities/sessions/library"
	"naokiagents/service/core/domain/llmusage"
)

func beginSSE(w http.ResponseWriter) (http.Flusher, error) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		return nil, fmt.Errorf("streaming unsupported")
	}
	header := w.Header()
	header.Set("Content-Type", "text/event-stream")
	header.Set("Cache-Control", "no-cache")
	header.Set("X-Accel-Buffering", "no")
	header.Set("Connection", "keep-alive")
	w.WriteHeader(http.StatusOK)
	flusher.Flush()
	return flusher, nil
}

func writeSSEFrame(w http.ResponseWriter, flusher http.Flusher, ev sendlib.StreamEvent) error {
	if ev.Kind == sendlib.EventKeepalive {
		if _, err := fmt.Fprintf(w, ": keepalive\n\n"); err != nil {
			return err
		}
		flusher.Flush()
		return nil
	}
	eventName, data, err := sseEventData(ev)
	if err != nil {
		return err
	}
	payload, err := json.Marshal(data)
	if err != nil {
		return err
	}
	if _, err := fmt.Fprintf(w, "event: %s\ndata: %s\n\n", eventName, payload); err != nil {
		return err
	}
	flusher.Flush()
	return nil
}

func WriteEventStream(w http.ResponseWriter, events sendlib.Stream) error {
	flusher, err := beginSSE(w)
	if err != nil {
		return err
	}
	for ev := range events {
		if err := writeSSEFrame(w, flusher, ev); err != nil {
			return err
		}
	}
	return nil
}

func sseEventData(ev sendlib.StreamEvent) (string, map[string]any, error) {
	var name string
	var data map[string]any
	switch ev.Kind {
	case sendlib.EventTextDelta:
		name, data = "text_delta", map[string]any{"delta": ev.Delta, "message_id": ev.MessageID}
	case sendlib.EventToolCallStarted:
		name, data = "tool_call_started", map[string]any{
			"call_id":    ev.ToolCallStarted.CallID,
			"name":       ev.ToolCallStarted.Name,
			"args":       ev.ToolCallStarted.Args,
			"message_id": ev.MessageID,
			"preview":    ev.ToolCallStarted.Preview,
		}
	case sendlib.EventToolCallFinished:
		name, data = "tool_call_finished", map[string]any{
			"call_id":    ev.ToolCallFinished.CallID,
			"status":     ev.ToolCallFinished.Status,
			"preview":    ev.ToolCallFinished.Preview,
			"message_id": ev.MessageID,
		}
	case sendlib.EventDone:
		scale := ev.Done.CreditsScaleFactor
		if scale <= 0 {
			scale = llmusage.DefaultCreditsScaleFactor
		}
		data = map[string]any{
			"stop_reason":          ev.Done.StopReason,
			"tokens":               ev.Done.Tokens,
			"credits_scaled":       ev.Done.CreditsScaled,
			"credits_scale_factor": scale,
			"plate_tokens":         ev.Done.PlateTokens,
			"plate_credits_scaled": ev.Done.PlateCreditsScaled,
		}
		if ev.Done.Message != "" {
			data["message"] = ev.Done.Message
		}
		name = "done"
	case sendlib.EventError:
		name, data = "error", map[string]any{
			"code":    ev.Error.Code,
			"message": ev.Error.Message,
		}
	case sendlib.EventKeepalive:
		name, data = "keepalive", map[string]any{}
	case sendlib.EventMessageCommitted:
		name, data = "message_committed", map[string]any{"message_id": ev.MessageID, "position": ev.Position}
	case sendlib.EventTurnEnded:
		name, data = "turn_ended", map[string]any{"status": ev.TurnEnded.Status, "stop_reason": ev.TurnEnded.StopReason}
	case sendlib.EventStreamEnd:
		return "stream_end", map[string]any{}, nil
	default:
		return "", nil, fmt.Errorf("unknown stream event kind %d", ev.Kind)
	}
	data["turn_id"] = ev.TurnID
	return name, data, nil
}
