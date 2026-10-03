package threadwindow

import (
	"context"

	"naokiagents/service/core/domain/ticket"
)

// MessageLister is the one repository method Tail needs.
type MessageLister interface {
	ListMessages(ctx context.Context, threadID string, offset, limit int) ([]ticket.Message, int, error)
}

// Tail returns the newest max rows of a thread, in read order.
//
// ListMessages pages from the head (published_at ASC), so asking for
// (offset 0, limit max) returns the OLDEST max rows: once a thread outgrows the
// window, the agent stops seeing the newest messages — including the one the
// user just sent. In stage on 2026-10-02 that was 41 of 297 session threads.
//
// A thread that fits is read exactly as before, with the same single query.
// A thread that does not fit is read from offset total-max, and the window is
// trimmed to start at a user message so it never opens with half a turn (a tool
// result whose call fell outside the window is rejected by providers).
func Tail(ctx context.Context, lister MessageLister, threadID string, max int) ([]ticket.Message, error) {
	rows, total, err := lister.ListMessages(ctx, threadID, 0, max)
	if err != nil {
		return nil, err
	}
	if max <= 0 || total <= len(rows) {
		return rows, nil
	}
	rows, _, err = lister.ListMessages(ctx, threadID, total-max, max)
	if err != nil {
		return nil, err
	}
	return trimToTurnStart(rows), nil
}

// trimToTurnStart drops leading rows up to the first user message. Without
// one, it still drops leading tool results, which would be orphans.
func trimToTurnStart(rows []ticket.Message) []ticket.Message {
	for i, m := range rows {
		if m.Author == ticket.AuthorUser && m.Kind == ticket.MessageKindProse {
			return rows[i:]
		}
	}
	for i, m := range rows {
		if m.Kind != ticket.MessageKindToolResult {
			return rows[i:]
		}
	}
	return nil
}
