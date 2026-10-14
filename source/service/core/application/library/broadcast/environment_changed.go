package broadcast

import (
	"encoding/json"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/broadcastenvelope"
)

type EnvironmentChanged struct {
	TicketID      string
	EnvironmentID string
	Status        string
	LastError     string
	ErrorSummary  string
	AppStatus     string
	AppError      string
}

var _ interfaces.BroadcastEnvelope = EnvironmentChanged{}

func (m EnvironmentChanged) Channels() []string {
	if m.TicketID == "" {
		return nil
	}
	return []string{"ticket:" + m.TicketID}
}

func (m EnvironmentChanged) ID() string { return "" }

func (m EnvironmentChanged) Kind() string { return broadcastenvelope.KindEnvironmentChanged }

func (m EnvironmentChanged) Data() []byte {
	payload := map[string]string{
		"ticket_id":      m.TicketID,
		"environment_id": m.EnvironmentID,
		"status":         m.Status,
	}
	if m.LastError != "" {
		payload["last_error"] = m.LastError
	}
	if m.ErrorSummary != "" {
		payload["error_summary"] = m.ErrorSummary
	}
	if m.AppStatus != "" {
		payload["app_status"] = m.AppStatus
	}
	if m.AppError != "" {
		payload["app_error"] = m.AppError
	}
	b, err := json.Marshal(payload)
	if err != nil {
		return []byte(`{}`)
	}
	return b
}
