package ticket_test

import (
	"testing"

	"naokiagents/service/core/domain/ticket"
)

// ---------------------------------------------------------------------------
// Constructor
// ---------------------------------------------------------------------------

func TestNewTicket(t *testing.T) {
	t.Run("valid", func(t *testing.T) {
		tk, err := ticket.NewTicket("tracker-1", "Fix bug", "Detailed description")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if tk.TicketTrackerID != "tracker-1" {
			t.Errorf("TicketTrackerID = %q, want %q", tk.TicketTrackerID, "tracker-1")
		}
		if tk.Name != "Fix bug" {
			t.Errorf("Name = %q, want %q", tk.Name, "Fix bug")
		}
		if tk.Status != ticket.StatusBacklog {
			t.Errorf("Status = %q, want %q", tk.Status, ticket.StatusBacklog)
		}
		if tk.Priority != 1 {
			t.Errorf("Priority = %d, want 1", tk.Priority)
		}
		if tk.CreatedAt.IsZero() {
			t.Error("CreatedAt should be set")
		}
	})

	t.Run("missing ticketTrackerID", func(t *testing.T) {
		if _, err := ticket.NewTicket("", "T", "D"); err == nil {
			t.Error("expected error for empty ticketTrackerID")
		}
	})

	t.Run("missing name", func(t *testing.T) {
		if _, err := ticket.NewTicket("tr-1", "", "D"); err == nil {
			t.Error("expected error for empty name")
		}
	})

	t.Run("missing description", func(t *testing.T) {
		if _, err := ticket.NewTicket("tr-1", "T", ""); err == nil {
			t.Error("expected error for empty description")
		}
	})
}

// ---------------------------------------------------------------------------
// TransitionTo
// ---------------------------------------------------------------------------

func TestTicket_TransitionTo(t *testing.T) {
	t.Run("valid transition", func(t *testing.T) {
		tk := &ticket.Ticket{ID: "t-1", TicketTrackerID: "tr-1", Status: ticket.StatusBacklog}
		evt, err := tk.TransitionTo(ticket.StatusTodo)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if evt == nil {
			t.Fatal("expected event, got nil")
		}
		if tk.Status != ticket.StatusTodo {
			t.Errorf("Status = %q, want %q", tk.Status, ticket.StatusTodo)
		}
		if evt.OldStatus != ticket.StatusBacklog || evt.NewStatus != ticket.StatusTodo {
			t.Errorf("event statuses = %q→%q, want BACKLOG→TODO", evt.OldStatus, evt.NewStatus)
		}
	})

	t.Run("invalid transition", func(t *testing.T) {
		tk := &ticket.Ticket{Status: ticket.StatusBacklog}
		_, err := tk.TransitionTo(ticket.StatusDone)
		if err == nil {
			t.Error("expected error for BACKLOG→DONE")
		}
	})

	t.Run("same status noop", func(t *testing.T) {
		tk := &ticket.Ticket{Status: ticket.StatusTodo}
		evt, err := tk.TransitionTo(ticket.StatusTodo)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if evt != nil {
			t.Error("expected nil event for same status")
		}
	})
}
