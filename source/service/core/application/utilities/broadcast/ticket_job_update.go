package broadcast

import (
	"encoding/json"
	"unicode/utf8"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/broadcastenvelope"
)

type TicketJobUpdate struct {
	TicketIDs []string
	JobID     string
	JobKind   string
	Action    string
	Details   string
}

var _ interfaces.BroadcastEnvelope = TicketJobUpdate{}

func (m TicketJobUpdate) Channels() []string {
	return TicketJobChannels(m.TicketIDs)
}

func (m TicketJobUpdate) ID() string { return "" }

func (m TicketJobUpdate) Kind() string { return broadcastenvelope.KindTicketJobUpdate }

func (m TicketJobUpdate) Data() []byte {
	type data struct {
		JobID   string `json:"jobId"`
		JobKind string `json:"jobKind"`
		Action  string `json:"action,omitempty"`
		Details string `json:"details,omitempty"`
	}

	const maxFieldRunes = 4000
	out := data{
		JobID:   m.JobID,
		JobKind: m.JobKind,
	}
	if m.Action != "" {
		out.Action = truncateRunes(m.Action, maxFieldRunes)
	}
	if m.Details != "" {
		out.Details = truncateRunes(m.Details, maxFieldRunes)
	}

	b, err := json.Marshal(out)
	if err != nil {
		return []byte(`{}`)
	}
	return b
}

func truncateRunes(s string, max int) string {
	if max <= 0 || s == "" {
		return ""
	}
	if utf8.RuneCountInString(s) <= max {
		return s
	}
	r := []rune(s)
	return string(r[:max]) + "…"
}
