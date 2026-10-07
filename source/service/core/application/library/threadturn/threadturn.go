package threadturn

import (
	"context"
	"fmt"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/services/conversations"
)

type Marker struct {
	ID       string
	Position int64
}

func Current(ctx context.Context, history interfaces.ConversationHistory, orgID, threadID string) (Marker, error) {
	state, err := history.ThreadState(ctx, conversations.GetThread{OrganizationID: orgID, ThreadID: threadID})
	if err != nil {
		return Marker{}, fmt.Errorf("turn state: %w", err)
	}
	if state.OpenTurnID == "" {
		return Marker{}, fmt.Errorf("turn state: open turn is empty")
	}
	row, err := history.GetMessage(ctx, conversations.GetMessage{
		OrganizationID: orgID,
		ThreadID:       threadID,
		MessageID:      state.OpenTurnID,
	})
	if err != nil {
		return Marker{}, fmt.Errorf("turn opening message: %w", err)
	}
	if row.Position == nil {
		return Marker{}, fmt.Errorf("turn opening message is not published")
	}
	return Marker{ID: row.ID, Position: *row.Position}, nil
}

// InterruptStore is the part of the history service an interrupt request needs.
type InterruptStore interface {
	ThreadState(ctx context.Context, q conversations.GetThread) (conversations.ThreadState, error)
	Append(ctx context.Context, cmd conversations.Append) ([]conversations.Message, error)
}

// RequestInterrupt records a durable interrupt for the thread's running turn:
// the event every replica's ShouldStop reads, so the turn stops wherever it
// runs. It reports whether a turn was running; with none, nothing is written.
func RequestInterrupt(ctx context.Context, store InterruptStore, orgID, threadID string) (bool, error) {
	state, err := store.ThreadState(ctx, conversations.GetThread{OrganizationID: orgID, ThreadID: threadID})
	if err != nil {
		return false, fmt.Errorf("read thread state: %w", err)
	}
	if state.RunningTurnID == "" {
		return false, nil
	}
	payload, err := conversations.NewPayload(conversations.EventView{Kind: conversations.EventInterruptRequested}, nil)
	if err != nil {
		return false, err
	}
	if _, err := store.Append(ctx, conversations.Append{
		OrganizationID: orgID, ThreadID: threadID,
		Messages: []conversations.NewMessage{{Type: conversations.TypeEvent, TurnID: &state.RunningTurnID, Payload: payload}},
	}); err != nil {
		return false, fmt.Errorf("persist interrupt request: %w", err)
	}
	return true, nil
}

// ShouldStop reports whether an interrupt was requested after the turn's
// opening row (after = its position): a request for an earlier turn does not
// stop this one.
func ShouldStop(ctx context.Context, history interfaces.ConversationHistory, orgID, threadID string, after int64) (bool, error) {
	state, err := history.ThreadState(ctx, conversations.GetThread{OrganizationID: orgID, ThreadID: threadID})
	if err != nil {
		return false, err
	}
	return state.LastInterruptPosition > after, nil
}

// Head is the commit a session turn ended on (see EventView.HeadSHA). The
// zero value records no commit: turns without a workspace, or a failed read.
type Head struct {
	SHA    string
	Branch string
}

func End(ctx context.Context, history interfaces.ConversationHistory, orgID, threadID string, marker Marker, status conversations.TurnStatus, stopReason string) (conversations.Message, error) {
	return EndAt(ctx, history, orgID, threadID, marker, status, stopReason, Head{})
}

// EndAt is End for a turn that knows the commit its workspace ended on. A
// head without a sha drops the branch too: the row only carries a point it
// can restore.
func EndAt(ctx context.Context, history interfaces.ConversationHistory, orgID, threadID string, marker Marker, status conversations.TurnStatus, stopReason string, head Head) (conversations.Message, error) {
	if head.SHA == "" {
		head.Branch = ""
	}
	payload, err := conversations.NewPayload(conversations.EventView{
		Kind:       conversations.EventTurnEnded,
		Status:     status,
		StopReason: stopReason,
		HeadSHA:    head.SHA,
		Branch:     head.Branch,
	}, nil)
	if err != nil {
		return conversations.Message{}, err
	}
	turnID := marker.ID
	rows, err := history.Append(ctx, conversations.Append{
		OrganizationID: orgID,
		ThreadID:       threadID,
		Messages: []conversations.NewMessage{{
			Type:    conversations.TypeEvent,
			TurnID:  &turnID,
			Payload: payload,
		}},
	})
	if err != nil {
		return conversations.Message{}, fmt.Errorf("persist turn ended: %w", err)
	}
	if len(rows) != 1 {
		return conversations.Message{}, fmt.Errorf("persist turn ended: append returned %d rows", len(rows))
	}
	return rows[0], nil
}

func Status(stopReason string, failed bool) conversations.TurnStatus {
	if stopReason == "INTERRUPTED" {
		return conversations.TurnInterrupted
	}
	if failed || stopReason == "PROVIDER_ERROR" || stopReason == "PERSISTENCE_ERROR" {
		return conversations.TurnFailed
	}
	return conversations.TurnCompleted
}
