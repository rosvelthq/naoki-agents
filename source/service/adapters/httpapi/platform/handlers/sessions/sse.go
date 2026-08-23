package sessions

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
		// Comment keeps proxies alive; named event drives the workbench "Thinking…" UI
		// (EventSource ignores SSE comments).
		if _, err := fmt.Fprintf(w, ": keepalive\n\n"); err != nil {
			return err
		}
		if _, err := fmt.Fprintf(w, "event: thinking\ndata: {}\n\n"); err != nil {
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

func sseEventData(ev sendlib.StreamEvent) (string, map[string]any, error) {
	switch ev.Kind {
	case sendlib.EventTextDelta:
		return "text_delta", map[string]any{"delta": ev.Delta}, nil
	case sendlib.EventToolCallStarted:
		return "tool_call_started", map[string]any{
			"call_id": ev.ToolCallStarted.CallID,
			"name":    ev.ToolCallStarted.Name,
			"args":    ev.ToolCallStarted.Args,
		}, nil
	case sendlib.EventToolCallFinished:
		return "tool_call_finished", map[string]any{
			"call_id": ev.ToolCallFinished.CallID,
			"status":  ev.ToolCallFinished.Status,
			"preview": ev.ToolCallFinished.Preview,
		}, nil
	case sendlib.EventDone:
		scale := ev.Done.CreditsScaleFactor
		if scale <= 0 {
			scale = llmusage.DefaultCreditsScaleFactor
		}
		data := map[string]any{
			"stop_reason":          ev.Done.StopReason,
			"tokens":               ev.Done.Tokens,
			"credits_scaled":       ev.Done.CreditsScaled,
			"credits_scale_factor": scale,
			"turn_count":           ev.Done.TurnCount,
			"plate_tokens":         ev.Done.PlateTokens,
			"plate_credits_scaled": ev.Done.PlateCreditsScaled,
		}
		if ev.Done.Message != "" {
			data["message"] = ev.Done.Message
		}
		return "done", data, nil
	case sendlib.EventError:
		return "error", map[string]any{
			"code":    ev.Error.Code,
			"message": ev.Error.Message,
		}, nil
	case sendlib.EventEnvironmentBooting:
		return "environment_booting", map[string]any{
			"environment_id": ev.EnvironmentBooting.EnvironmentID,
			"ticket_id":      ev.EnvironmentBooting.TicketID,
			"message":        ev.EnvironmentBooting.Message,
		}, nil
	case sendlib.EventEnvironmentReady:
		return "environment_ready", map[string]any{
			"environment_id": ev.EnvironmentReady.EnvironmentID,
			"endpoints":      ev.EnvironmentReady.Endpoints,
		}, nil
	case sendlib.EventEnvironmentFailed:
		return "environment_failed", map[string]any{
			"code":    ev.EnvironmentFailed.Code,
			"message": ev.EnvironmentFailed.Message,
		}, nil
	case sendlib.EventEnvironmentSleeping:
		return "environment_sleeping", map[string]any{
			"message": ev.EnvironmentSleeping.Message,
		}, nil
	case sendlib.EventSessionSummaryUpdated:
		return "session_summary_updated", map[string]any{
			"name":        ev.SessionSummaryUpdated.Name,
			"description": ev.SessionSummaryUpdated.Description,
		}, nil
	case sendlib.EventInboundInjected:
		return "inbound_injected", map[string]any{
			"inbound_id": ev.InboundInjected.InboundID,
			"message_id": ev.InboundInjected.MessageID,
			"content":    ev.InboundInjected.Content,
			"delivery":   ev.InboundInjected.Delivery,
		}, nil
	case sendlib.EventKeepalive:
		return "thinking", map[string]any{}, nil
	default:
		return "", nil, fmt.Errorf("unknown stream event kind %d", ev.Kind)
	}
}
