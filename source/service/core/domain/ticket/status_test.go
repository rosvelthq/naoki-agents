package ticket_test

import (
	"testing"

	"naokiagents/service/core/domain/ticket"
)

func TestStatus_String(t *testing.T) {
	tests := []struct {
		status ticket.Status
		want   string
	}{
		{ticket.StatusBacklog, "BACKLOG"},
		{ticket.StatusTodo, "TODO"},
		{ticket.StatusDoing, "DOING"},
		{ticket.StatusReviewing, "REVIEWING"},
		{ticket.StatusBlocked, "BLOCKED"},
		{ticket.StatusDone, "DONE"},
		{ticket.StatusCancelled, "CANCELLED"},
	}
	for _, tt := range tests {
		if got := tt.status.String(); got != tt.want {
			t.Errorf("Status(%q).String() = %q, want %q", tt.status, got, tt.want)
		}
	}
}

func TestStatus_IsProcessable(t *testing.T) {
	processable := map[ticket.Status]bool{
		ticket.StatusBacklog:   true,
		ticket.StatusTodo:      true,
		ticket.StatusDoing:     false,
		ticket.StatusReviewing: false,
		ticket.StatusBlocked:   false,
		ticket.StatusDone:      false,
		ticket.StatusCancelled: false,
	}
	for s, want := range processable {
		if got := s.IsProcessable(); got != want {
			t.Errorf("%q.IsProcessable() = %v, want %v", s, got, want)
		}
	}
}

func TestStatus_IsFinal(t *testing.T) {
	final := map[ticket.Status]bool{
		ticket.StatusBacklog:   false,
		ticket.StatusTodo:      false,
		ticket.StatusDoing:     false,
		ticket.StatusReviewing: false,
		ticket.StatusBlocked:   false,
		ticket.StatusDone:      true,
		ticket.StatusCancelled: true,
	}
	for s, want := range final {
		if got := s.IsFinal(); got != want {
			t.Errorf("%q.IsFinal() = %v, want %v", s, got, want)
		}
	}
}

func TestStatus_IsBlocked(t *testing.T) {
	for _, s := range allStatuses() {
		want := s == ticket.StatusBlocked
		if got := s.IsBlocked(); got != want {
			t.Errorf("%q.IsBlocked() = %v, want %v", s, got, want)
		}
	}
}

func TestStatus_CanTransitionTo_ValidTransitions(t *testing.T) {
	valid := []struct {
		from, to ticket.Status
	}{
		// backlog
		{ticket.StatusBacklog, ticket.StatusTodo},
		{ticket.StatusBacklog, ticket.StatusCancelled},
		// todo
		{ticket.StatusTodo, ticket.StatusDoing},
		{ticket.StatusTodo, ticket.StatusBlocked},
		{ticket.StatusTodo, ticket.StatusCancelled},
		// doing
		{ticket.StatusDoing, ticket.StatusReviewing},
		{ticket.StatusDoing, ticket.StatusBlocked},
		{ticket.StatusDoing, ticket.StatusCancelled},
		{ticket.StatusDoing, ticket.StatusTodo},
		// reviewing
		{ticket.StatusReviewing, ticket.StatusDoing},
		{ticket.StatusReviewing, ticket.StatusDone},
		{ticket.StatusReviewing, ticket.StatusBlocked},
		{ticket.StatusReviewing, ticket.StatusCancelled},
		// blocked
		{ticket.StatusBlocked, ticket.StatusTodo},
		// cancelled → reopen
		{ticket.StatusCancelled, ticket.StatusTodo},
	}
	for _, tt := range valid {
		if !tt.from.CanTransitionTo(tt.to) {
			t.Errorf("%q → %q should be valid", tt.from, tt.to)
		}
	}
}

func TestStatus_CanTransitionTo_InvalidTransitions(t *testing.T) {
	invalid := []struct {
		from, to ticket.Status
	}{
		// backlog cannot skip
		{ticket.StatusBacklog, ticket.StatusDoing},
		{ticket.StatusBacklog, ticket.StatusDone},
		{ticket.StatusBacklog, ticket.StatusBlocked},
		{ticket.StatusBacklog, ticket.StatusReviewing},
		// todo cannot go directly to done or reviewing
		{ticket.StatusTodo, ticket.StatusDone},
		{ticket.StatusTodo, ticket.StatusReviewing},
		// doing cannot go directly to done
		{ticket.StatusDoing, ticket.StatusDone},
		// reviewing cannot go to backlog
		{ticket.StatusReviewing, ticket.StatusBacklog},
		{ticket.StatusReviewing, ticket.StatusTodo},
		// blocked can only go to todo
		{ticket.StatusBlocked, ticket.StatusDoing},
		{ticket.StatusBlocked, ticket.StatusDone},
		{ticket.StatusBlocked, ticket.StatusCancelled},
		{ticket.StatusBlocked, ticket.StatusReviewing},
		// done is terminal
		{ticket.StatusDone, ticket.StatusBacklog},
		{ticket.StatusDone, ticket.StatusTodo},
		{ticket.StatusDone, ticket.StatusDoing},
		{ticket.StatusDone, ticket.StatusReviewing},
		{ticket.StatusDone, ticket.StatusBlocked},
		{ticket.StatusDone, ticket.StatusCancelled},
		// cancelled can only reopen to todo
		{ticket.StatusCancelled, ticket.StatusDoing},
		{ticket.StatusCancelled, ticket.StatusDone},
		{ticket.StatusCancelled, ticket.StatusBlocked},
	}
	for _, tt := range invalid {
		if tt.from.CanTransitionTo(tt.to) {
			t.Errorf("%q → %q should be invalid", tt.from, tt.to)
		}
	}
}

func TestStatus_ValidateTransition_SameStatus(t *testing.T) {
	for _, s := range allStatuses() {
		if err := s.ValidateTransition(s); err != nil {
			t.Errorf("%q → %q (same) should return nil, got: %v", s, s, err)
		}
	}
}

func TestStatus_ValidateTransition_Valid(t *testing.T) {
	if err := ticket.StatusBacklog.ValidateTransition(ticket.StatusTodo); err != nil {
		t.Errorf("unexpected error: %v", err)
	}
}

func TestStatus_ValidateTransition_Invalid(t *testing.T) {
	if err := ticket.StatusDone.ValidateTransition(ticket.StatusDoing); err == nil {
		t.Error("expected error for DONE → DOING, got nil")
	}
}

func allStatuses() []ticket.Status {
	return []ticket.Status{
		ticket.StatusBacklog,
		ticket.StatusTodo,
		ticket.StatusDoing,
		ticket.StatusReviewing,
		ticket.StatusBlocked,
		ticket.StatusDone,
		ticket.StatusCancelled,
	}
}
