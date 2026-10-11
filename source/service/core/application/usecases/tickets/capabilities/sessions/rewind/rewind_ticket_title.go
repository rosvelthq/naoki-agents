package rewind

import (
	"context"
	"fmt"
	"time"

	"naokiagents/service/core/application/library/sessionstate"
	"naokiagents/services/conversations"
)

// syncTicketTitleAfterRewind aligns the ticket name with the fork's latest state
// when the name is still automatic. Best effort: the caller logs an error and
// the rewind still succeeds.
func (u *UseCase) syncTicketTitleAfterRewind(ctx context.Context, org, ticketID, oldThread, forkThread string) error {
	rows, err := u.conversations.LatestEvents(ctx, conversations.LatestEvents{
		OrganizationID: org, ThreadIDs: []string{oldThread, forkThread}, Kind: conversations.EventState,
	})
	if err != nil {
		return fmt.Errorf("read state events: %w", err)
	}
	forkRow, ok := rows[forkThread]
	if !ok {
		return nil
	}
	forkState, err := sessionstate.StateFromEvent(forkRow)
	if err != nil {
		return fmt.Errorf("decode fork state: %w", err)
	}
	if forkState == nil {
		return nil
	}
	var priorTitle string
	if oldRow, ok := rows[oldThread]; ok {
		if prev, err := sessionstate.StateFromEvent(oldRow); err != nil {
			return fmt.Errorf("decode prior state: %w", err)
		} else if prev != nil {
			priorTitle = prev.Title
		}
	}
	tk, err := u.tickets.GetByID(ctx, ticketID)
	if err != nil {
		return fmt.Errorf("load ticket: %w", err)
	}
	if tk == nil {
		return nil
	}
	if tk.OrganizationID != "" && tk.OrganizationID != org {
		return fmt.Errorf("ticket %s is not in organization %s", ticketID, org)
	}
	opening := func() string { return sessionstate.OpeningMessage(ctx, u.conversations, org, forkThread) }
	if !sessionstate.ApplyRewindTitle(tk, priorTitle, forkState, opening) {
		return nil
	}
	tk.UpdatedAt = time.Now()
	if err := u.tickets.Update(ctx, *tk); err != nil {
		return fmt.Errorf("update ticket: %w", err)
	}
	return nil
}
