// Package library creates the ticket portion shared by interactive session
// entry points.
package library

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"naokiagents/service/core/application/library/ticketthreads"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/ports/output"
)

const (
	DefaultName        = "New session"
	DefaultDescription = "Interactive workspace session"
	MaxNameRunes       = 200
)

type Input struct {
	TrackerID   string
	AccountID   string
	Name        string
	Description string
}

// CreateTicket creates an interactive ticket, assigns its creator, and
// provisions its non-chat ticket threads. The caller creates or forks the chat
// and remains responsible for deleting the ticket if a later step fails.
func CreateTicket(ctx context.Context, tickets output.TicketRepository, members output.TicketMemberRepository, in Input) (ticket.Ticket, error) {
	name, description := DefaultName, DefaultDescription
	if value := strings.TrimSpace(in.Name); value != "" {
		name = value
	}
	if value := strings.TrimSpace(in.Description); value != "" {
		description = value
	}
	t, err := ticket.NewTicket(in.TrackerID, name, description)
	if err != nil {
		return ticket.Ticket{}, fmt.Errorf("new session ticket: %w", err)
	}
	t.Kind = ticket.KindInteractive
	t.Status = ticket.StatusInProgress
	t.Substatus = string(ticket.StatusInProgress)
	t.Agentic = nil
	t.CreatorAccountID = &in.AccountID
	t.Purpose = ""
	t.CreatedAt = time.Now()
	t.UpdatedAt = t.CreatedAt

	id, err := tickets.Create(ctx, *t)
	if err != nil {
		return ticket.Ticket{}, fmt.Errorf("create session ticket: %w", err)
	}
	t.ID = id
	cleanup := func(err error) (ticket.Ticket, error) {
		if deleteErr := tickets.Delete(context.WithoutCancel(ctx), id); deleteErr != nil {
			slog.Error("delete partial session ticket", "ticket", id, "err", deleteErr)
		}
		return ticket.Ticket{}, err
	}
	if err := members.Add(ctx, id, in.AccountID); err != nil {
		return cleanup(fmt.Errorf("add session member: %w", err))
	}
	if err := ticketthreads.EnsureDefaults(ctx, tickets, id); err != nil {
		return cleanup(fmt.Errorf("ensure ticket threads: %w", err))
	}
	return *t, nil
}
