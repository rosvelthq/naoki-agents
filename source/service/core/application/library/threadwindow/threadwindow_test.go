package threadwindow

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"naokiagents/service/core/domain/ticket"
)

// pagedLister mimics ticketrepository.ListMessages: OFFSET/LIMIT over the
// thread in read order (LIMIT 0 = no limit), plus the full count.
type pagedLister struct {
	rows  []ticket.Message
	calls [][2]int
	err   error
}

func (p *pagedLister) ListMessages(_ context.Context, _ string, offset, limit int) ([]ticket.Message, int, error) {
	p.calls = append(p.calls, [2]int{offset, limit})
	if p.err != nil {
		return nil, 0, p.err
	}
	if offset > len(p.rows) {
		offset = len(p.rows)
	}
	end := len(p.rows)
	if limit > 0 && offset+limit < end {
		end = offset + limit
	}
	return p.rows[offset:end], len(p.rows), nil
}

// turnRows builds n turns of: user prose, agent assistant (one tool call), tool result.
func turnRows(turns int) []ticket.Message {
	var rows []ticket.Message
	for i := range turns {
		rows = append(rows,
			ticket.Message{ID: fmt.Sprintf("u%d", i), Author: ticket.AuthorUser, Kind: ticket.MessageKindProse},
			ticket.Message{ID: fmt.Sprintf("a%d", i), Author: ticket.AuthorAgent, Kind: ticket.MessageKindAssistant},
			ticket.Message{ID: fmt.Sprintf("r%d", i), Author: ticket.AuthorSystem, Kind: ticket.MessageKindToolResult},
		)
	}
	return rows
}

func TestTailFitsReadsLikeBefore(t *testing.T) {
	l := &pagedLister{rows: turnRows(10)} // 30 rows
	got, err := Tail(context.Background(), l, "th", 200)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 30 || got[0].ID != "u0" || got[29].ID != "r9" {
		t.Fatalf("a thread that fits must come back whole, got %d rows %s..%s", len(got), got[0].ID, got[len(got)-1].ID)
	}
	if len(l.calls) != 1 || l.calls[0] != [2]int{0, 200} {
		t.Fatalf("a thread that fits must cost the same single query as before, got %v", l.calls)
	}
}

func TestTailOverflowKeepsTheNewest(t *testing.T) {
	l := &pagedLister{rows: turnRows(100)} // 300 rows; newest is r99
	got, err := Tail(context.Background(), l, "th", 200)
	if err != nil {
		t.Fatal(err)
	}
	if last := got[len(got)-1].ID; last != "r99" {
		t.Fatalf("the newest row must be in the window, last is %s", last)
	}
	// offset 100 lands on u33 (row 99 = r32, row 100 = u33): already a turn start.
	if first := got[0]; first.Author != ticket.AuthorUser || first.Kind != ticket.MessageKindProse {
		t.Fatalf("the window must open on a user message, opens on %s (%s/%s)", first.ID, first.Author, first.Kind)
	}
	if len(got) > 200 {
		t.Fatalf("window larger than max: %d", len(got))
	}
}

func TestTailTrimsHalfATurn(t *testing.T) {
	l := &pagedLister{rows: turnRows(100)} // 300 rows
	// max 199 → offset 101 lands on a33: the window would open mid-turn.
	got, err := Tail(context.Background(), l, "th", 199)
	if err != nil {
		t.Fatal(err)
	}
	if got[0].ID != "u34" {
		t.Fatalf("window must skip the half turn and open on the next user message, opens on %s", got[0].ID)
	}
	if got[len(got)-1].ID != "r99" {
		t.Fatalf("newest row lost: %s", got[len(got)-1].ID)
	}
}

func TestTailWithoutUserDropsOrphanResults(t *testing.T) {
	var rows []ticket.Message
	for i := range 300 {
		kind := ticket.MessageKindAssistant
		if i%2 == 1 {
			kind = ticket.MessageKindToolResult
		}
		rows = append(rows, ticket.Message{ID: fmt.Sprint(i), Author: ticket.AuthorAgent, Kind: kind})
	}
	l := &pagedLister{rows: rows}
	got, err := Tail(context.Background(), l, "th", 199) // offset 101 → a tool result
	if err != nil {
		t.Fatal(err)
	}
	if got[0].Kind == ticket.MessageKindToolResult {
		t.Fatalf("window must not open on an orphan tool result")
	}
	if got[len(got)-1].ID != "299" {
		t.Fatalf("newest row lost: %s", got[len(got)-1].ID)
	}
}

func TestTailPropagatesErrors(t *testing.T) {
	boom := errors.New("boom")
	if _, err := Tail(context.Background(), &pagedLister{err: boom}, "th", 200); !errors.Is(err, boom) {
		t.Fatalf("want boom, got %v", err)
	}
}
