package library

import (
	"encoding/json"
	"errors"
	"iter"

	"naokiagents/service/core/domain/ticket"
)

type Stream = iter.Seq[StreamEvent]

func Drain(s Stream) {
	if s == nil {
		return
	}
	for range s {
	}
}

type EventKind int

const (
	EventTextDelta EventKind = iota
	EventToolCallStarted
	EventToolCallFinished
	EventDone
	EventError
	EventEnvironmentBooting
	EventEnvironmentReady
	EventEnvironmentFailed
	EventEnvironmentSleeping
	EventSessionSummaryUpdated
	EventKeepalive
	EventInboundInjected
	EventMessageCommitted
	EventTurnEnded
	EventStreamEnd
)

type StreamEvent struct {
	Kind                  EventKind
	TurnID                string
	MessageID             string
	Position              int64
	Delta                 string
	ToolCallStarted       ToolCallStartedPayload
	ToolCallFinished      ToolCallFinishedPayload
	Done                  DonePayload
	Error                 ErrorPayload
	EnvironmentBooting    EnvironmentPayload
	EnvironmentReady      EnvironmentReadyPayload
	EnvironmentFailed     EnvironmentFailedPayload
	EnvironmentSleeping   EnvironmentSleepingPayload
	SessionSummaryUpdated SessionSummaryPayload
	InboundInjected       InboundInjectedPayload
	TurnEnded             TurnEndedPayload
}

type InboundInjectedPayload struct {
	InboundID string
	MessageID string
	Content   string
	Delivery  string
}

type ToolCallStartedPayload struct {
	CallID  string
	Name    string
	Args    json.RawMessage
	Preview string
}

type ToolCallFinishedPayload struct {
	CallID  string
	Status  string
	Preview string
}

type DonePayload struct {
	StopReason         string
	Message            string
	Tokens             int
	CreditsScaled      int64
	CreditsScaleFactor int64
	TurnCount          int
	PlateTokens        int
	PlateCreditsScaled int64
}

type ErrorPayload struct {
	Code    string
	Message string
}

type TurnEndedPayload struct {
	Status     string
	StopReason string
}

type EnvironmentPayload struct {
	EnvironmentID string
	TicketID      string
	Message       string
}

type EnvironmentReadyPayload struct {
	EnvironmentID string
	Endpoints     []map[string]any
}

type EnvironmentFailedPayload struct {
	Code    string
	Message string
}

type EnvironmentSleepingPayload struct {
	Message string
}

type SessionSummaryPayload struct {
	Name        string
	Description string
}

func ErrorStreamEvent(err error) StreamEvent {
	code := "error"
	if errors.Is(err, ticket.ErrBusy) {
		code = "session_busy"
	}
	return StreamEvent{
		Kind:  EventError,
		Error: ErrorPayload{Code: code, Message: err.Error()},
	}
}

func UnexpectedEndStreamEvent() StreamEvent {
	return StreamEvent{
		Kind:  EventError,
		Error: ErrorPayload{Code: "error", Message: "stream ended unexpectedly"},
	}
}
