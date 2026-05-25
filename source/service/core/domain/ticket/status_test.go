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
		{ticket.StatusToDo, "TO_DO"},
		{ticket.StatusInProgress, "IN_PROGRESS"},
		{ticket.StatusInReview, "IN_REVIEW"},
		{ticket.StatusBlocked, "BLOCKED"},
		{ticket.StatusDone, "DONE"},
		{ticket.StatusDelivered, "DELIVERED"},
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
		ticket.StatusBacklog:    true,
		ticket.StatusToDo:       true,
		ticket.StatusInProgress: false,
		ticket.StatusInReview:   false,
		ticket.StatusBlocked:    false,
		ticket.StatusDone:       false,
		ticket.StatusDelivered:  false,
		ticket.StatusCancelled:  false,
	}
	for s, want := range processable {
		if got := s.IsProcessable(); got != want {
			t.Errorf("%q.IsProcessable() = %v, want %v", s, got, want)
		}
	}
}

func TestStatus_IsFinal(t *testing.T) {
	final := map[ticket.Status]bool{
		ticket.StatusBacklog:    false,
		ticket.StatusToDo:       false,
		ticket.StatusInProgress: false,
		ticket.StatusInReview:   false,
		ticket.StatusBlocked:    false,
		ticket.StatusDone:       false, // DONE → DELIVERED allowed; DONE is not terminal
		ticket.StatusDelivered:  true,
		ticket.StatusCancelled:  true,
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
		{ticket.StatusBacklog, ticket.StatusToDo},
		{ticket.StatusBacklog, ticket.StatusCancelled},
		// to_do
		{ticket.StatusToDo, ticket.StatusInProgress},
		{ticket.StatusToDo, ticket.StatusBlocked},
		{ticket.StatusToDo, ticket.StatusCancelled},
		// in_progress
		{ticket.StatusInProgress, ticket.StatusInReview},
		{ticket.StatusInProgress, ticket.StatusBlocked},
		{ticket.StatusInProgress, ticket.StatusCancelled},
		{ticket.StatusInProgress, ticket.StatusToDo},
		// in_review
		{ticket.StatusInReview, ticket.StatusInProgress},
		{ticket.StatusInReview, ticket.StatusDone},
		{ticket.StatusInReview, ticket.StatusBlocked},
		{ticket.StatusInReview, ticket.StatusCancelled},
		// blocked
		{ticket.StatusBlocked, ticket.StatusToDo},
		// done → delivered
		{ticket.StatusDone, ticket.StatusDelivered},
		// cancelled → reopen
		{ticket.StatusCancelled, ticket.StatusToDo},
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
		{ticket.StatusBacklog, ticket.StatusInProgress},
		{ticket.StatusBacklog, ticket.StatusDone},
		{ticket.StatusBacklog, ticket.StatusBlocked},
		{ticket.StatusBacklog, ticket.StatusInReview},
		// to_do cannot go directly to done or in_review
		{ticket.StatusToDo, ticket.StatusDone},
		{ticket.StatusToDo, ticket.StatusInReview},
		// in_progress cannot go directly to done
		{ticket.StatusInProgress, ticket.StatusDone},
		// in_review cannot go to backlog or to_do
		{ticket.StatusInReview, ticket.StatusBacklog},
		{ticket.StatusInReview, ticket.StatusToDo},
		// blocked can only go to to_do
		{ticket.StatusBlocked, ticket.StatusInProgress},
		{ticket.StatusBlocked, ticket.StatusDone},
		{ticket.StatusBlocked, ticket.StatusCancelled},
		{ticket.StatusBlocked, ticket.StatusInReview},
		// done can only go to delivered
		{ticket.StatusDone, ticket.StatusBacklog},
		{ticket.StatusDone, ticket.StatusToDo},
		{ticket.StatusDone, ticket.StatusInProgress},
		{ticket.StatusDone, ticket.StatusInReview},
		{ticket.StatusDone, ticket.StatusBlocked},
		{ticket.StatusDone, ticket.StatusCancelled},
		// delivered is terminal
		{ticket.StatusDelivered, ticket.StatusBacklog},
		{ticket.StatusDelivered, ticket.StatusDone},
		// cancelled can only reopen to to_do
		{ticket.StatusCancelled, ticket.StatusInProgress},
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
	if err := ticket.StatusBacklog.ValidateTransition(ticket.StatusToDo); err != nil {
		t.Errorf("unexpected error: %v", err)
	}
}

func TestStatus_ValidateTransition_Invalid(t *testing.T) {
	if err := ticket.StatusDelivered.ValidateTransition(ticket.StatusInProgress); err == nil {
		t.Error("expected error for DELIVERED → IN_PROGRESS, got nil")
	}
}

func allStatuses() []ticket.Status {
	return []ticket.Status{
		ticket.StatusBacklog,
		ticket.StatusToDo,
		ticket.StatusInProgress,
		ticket.StatusInReview,
		ticket.StatusBlocked,
		ticket.StatusDone,
		ticket.StatusDelivered,
		ticket.StatusCancelled,
	}
}
