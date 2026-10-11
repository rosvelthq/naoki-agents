package sessionstate

import (
	"fmt"

	"naokiagents/services/conversations"
)

// StateFromEvent decodes a state event row, or nil when the row is not one.
func StateFromEvent(row conversations.Message) (*conversations.StateView, error) {
	var view conversations.EventView
	if err := row.Payload.DecodeView(&view); err != nil {
		return nil, fmt.Errorf("session state: decode state: %w", err)
	}
	if view.Kind != conversations.EventState || view.State == nil {
		return nil, nil
	}
	return view.State, nil
}
