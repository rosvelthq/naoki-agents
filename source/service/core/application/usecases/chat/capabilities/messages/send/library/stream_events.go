package library

import (
	"encoding/json"
	"errors"
	"iter"

	"naokiagents/service/core/domain/chat"
)

type Stream = iter.Seq[StreamEvent]

// Drain runs stream cleanup when the consumer will not range over events.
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
	EventMessageCommitted
	EventTurnEnded
	EventStreamEnd
)

type StreamEvent struct {
	Kind             EventKind
	TurnID           string
	MessageID        string
	Position         int64
	Delta            string
	ToolCallStarted  ToolCallStartedPayload
	ToolCallFinished ToolCallFinishedPayload
	Done             DonePayload
	Error            ErrorPayload
	TurnEnded        TurnEndedPayload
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
	Tokens             int
	CreditsScaled      int64
	CreditsScaleFactor int64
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

func ErrorStreamEvent(err error) StreamEvent {
	code := "error"
	if errors.Is(err, chat.ErrBusy) {
		code = "conversation_busy"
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
