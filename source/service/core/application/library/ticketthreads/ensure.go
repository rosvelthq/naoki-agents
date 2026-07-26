// Package ticketthreads ensures per-ticket thread cardinality (D-THR-10).
package ticketthreads

import (
	"context"
	"fmt"

	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/ports/output"
)

// listAll is limit=0 so the postgres adapter applies LIMIT NULL (no cap).
// A fixed page size would miss SYSTEM/DISCUSSION when a ticket has many newer threads.
const listAll = 0

// EnsureDefaults creates the required SYSTEM (exactly one) and at least one
// DISCUSSION thread when missing. Idempotent.
func EnsureDefaults(ctx context.Context, tickets output.TicketRepository, ticketID string) error {
	if tickets == nil {
		return fmt.Errorf("ticketthreads: repository is nil")
	}
	if ticketID == "" {
		return fmt.Errorf("ticketthreads: ticket id required")
	}
	if _, err := FindOrCreateSystem(ctx, tickets, ticketID); err != nil {
		return err
	}
	if _, err := ensureOneDiscussion(ctx, tickets, ticketID); err != nil {
		return err
	}
	return nil
}

// FindOrCreateSystem returns the ticket's SYSTEM thread, creating it when absent.
func FindOrCreateSystem(ctx context.Context, tickets output.TicketRepository, ticketID string) (ticket.Thread, error) {
	return findOrCreateByType(ctx, tickets, ticketID, ticket.ThreadSystem)
}

// FindOrCreateChat returns the ticket's CHAT thread (the session conversation),
// creating it when absent. Lets any ticket back a session on demand, not just
// session-origin (INTERACTIVE) tickets that seed CHAT at creation.
func FindOrCreateChat(ctx context.Context, tickets output.TicketRepository, ticketID string) (ticket.Thread, error) {
	return findOrCreateByType(ctx, tickets, ticketID, ticket.ThreadChat)
}

func ensureOneDiscussion(ctx context.Context, tickets output.TicketRepository, ticketID string) (ticket.Thread, error) {
	return findOrCreateByType(ctx, tickets, ticketID, ticket.ThreadDiscussion)
}

func findOrCreateByType(ctx context.Context, tickets output.TicketRepository, ticketID string, typ ticket.ThreadType) (ticket.Thread, error) {
	if tickets == nil {
		return ticket.Thread{}, fmt.Errorf("ticketthreads: repository is nil")
	}
	if th, ok, err := findByType(ctx, tickets, ticketID, typ); err != nil {
		return ticket.Thread{}, err
	} else if ok {
		return th, nil
	}

	newThread := ticket.Thread{TicketID: ticketID, Type: typ}
	id, err := tickets.CreateThread(ctx, newThread)
	if err != nil {
		// Concurrent create: another writer may have inserted the singleton SYSTEM.
		if th, ok, findErr := findByType(ctx, tickets, ticketID, typ); findErr != nil {
			return ticket.Thread{}, findErr
		} else if ok {
			return th, nil
		}
		return ticket.Thread{}, fmt.Errorf("create %s thread: %w", typ, err)
	}
	newThread.ID = id
	return newThread, nil
}

func findByType(ctx context.Context, tickets output.TicketRepository, ticketID string, typ ticket.ThreadType) (ticket.Thread, bool, error) {
	threads, _, err := tickets.ListThreads(ctx, ticketID, 0, listAll)
	if err != nil {
		return ticket.Thread{}, false, fmt.Errorf("list threads: %w", err)
	}
	for _, th := range threads {
		if th.Type == typ {
			return th, true, nil
		}
	}
	return ticket.Thread{}, false, nil
}
