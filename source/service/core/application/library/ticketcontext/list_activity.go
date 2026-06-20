package ticketcontext

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"naokiagents/service/core/domain/ticketevent"
)

// ListActivity returns recent ticket events after org scope check.
func ListActivity(ctx context.Context, r Repos, scope JobScope, ticketID string, limit int) ([]ActivityRow, error) {
	if _, _, err := ResolveTicket(ctx, r, scope, ticketID); err != nil {
		return nil, err
	}
	if limit <= 0 {
		limit = defaultEventLimit
	}
	if limit > maxEventLimit {
		limit = maxEventLimit
	}
	if r.Events == nil {
		return nil, nil
	}
	events, _, err := r.Events.ListByTicket(ctx, ticketID, 0, limit)
	if err != nil {
		return nil, fmt.Errorf("list activity: %w", err)
	}
	out := make([]ActivityRow, 0, len(events))
	for _, ev := range events {
		out = append(out, ActivityRow{
			ID:        ev.ID,
			Kind:      ev.Kind,
			Status:    ev.Status,
			CreatedAt: ev.CreatedAt.UTC().Format(time.RFC3339),
			Summary:   summarizeEvent(ev),
		})
	}
	return out, nil
}

func summarizeEvent(ev ticketevent.Event) string {
	raw := strings.TrimSpace(string(ev.Payload))
	if raw == "" || raw == "null" {
		return string(ev.Kind) + " " + string(ev.Status)
	}
	var generic map[string]any
	if err := json.Unmarshal(ev.Payload, &generic); err != nil {
		return string(ev.Kind) + " " + string(ev.Status)
	}
	for _, key := range []string{"display_message", "technical_message", "summary", "reason", "message"} {
		if v, ok := generic[key].(string); ok && strings.TrimSpace(v) != "" {
			s := strings.TrimSpace(v)
			if len(s) > 240 {
				return s[:240] + "…"
			}
			return s
		}
	}
	return string(ev.Kind) + " " + string(ev.Status)
}
