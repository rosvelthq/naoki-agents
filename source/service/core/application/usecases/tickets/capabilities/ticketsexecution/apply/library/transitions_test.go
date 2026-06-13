package library_test

import (
	"encoding/json"
	"testing"

	execpayload "naokiagents/service/core/application/library/ticketeventappend/executed"
	applib "naokiagents/service/core/application/usecases/tickets/capabilities/ticketsexecution/apply/library"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/domain/ticketevent"
	"naokiagents/service/core/domain/ticketexecution"
)

func TestEventStatus(t *testing.T) {
	if got := applib.EventStatus(ticketexecution.StatusSucceeded); got != ticketevent.StatusSucceeded {
		t.Fatalf("Succeeded = %q, want SUCCEEDED", got)
	}
	if got := applib.EventStatus(ticketexecution.StatusFailed); got != ticketevent.StatusFailed {
		t.Fatalf("Failed = %q, want FAILED", got)
	}
}

func TestTargetTicketStatus(t *testing.T) {
	cases := []struct {
		in   ticketexecution.Status
		want ticket.Status
	}{
		{ticketexecution.StatusSucceeded, ticket.StatusInReview},
		{ticketexecution.StatusGaveUp, ticket.StatusBlocked},
		{ticketexecution.StatusFailed, ticket.StatusToDo},
		{ticketexecution.StatusAborted, ticket.StatusToDo},
		{ticketexecution.StatusRunning, ""},
	}
	for _, tc := range cases {
		if got := applib.TargetTicketStatus(tc.in); got != tc.want {
			t.Errorf("TargetTicketStatus(%s) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestFinalHopAgentic(t *testing.T) {
	blocked := applib.FinalHopAgentic(ticket.StatusBlocked)
	if blocked == nil || *blocked != ticket.AgenticUnworkable {
		t.Fatalf("Blocked hop = %v", blocked)
	}
	todo := applib.FinalHopAgentic(ticket.StatusToDo)
	if todo == nil || *todo != ticket.AgenticReturned {
		t.Fatalf("Todo hop = %v", todo)
	}
	if applib.FinalHopAgentic(ticket.StatusInReview) != nil {
		t.Fatal("IN_REVIEW should not set agentic on final hop")
	}
}

func TestTransitionPath(t *testing.T) {
	t.Run("same status", func(t *testing.T) {
		same, err := applib.TransitionPath(ticket.StatusInProgress, ticket.StatusInProgress)
		if err != nil {
			t.Fatal(err)
		}
		if same != nil {
			t.Fatalf("same status = %v, want nil", same)
		}
	})

	t.Run("direct hop", func(t *testing.T) {
		path, err := applib.TransitionPath(ticket.StatusInProgress, ticket.StatusInReview)
		if err != nil {
			t.Fatal(err)
		}
		if len(path) != 1 || path[0] != ticket.StatusInReview {
			t.Fatalf("path = %v", path)
		}
	})

	t.Run("todo to in review", func(t *testing.T) {
		path, err := applib.TransitionPath(ticket.StatusToDo, ticket.StatusInReview)
		if err != nil {
			t.Fatal(err)
		}
		if len(path) != 2 || path[0] != ticket.StatusInProgress || path[1] != ticket.StatusInReview {
			t.Fatalf("TO_DO→IN_REVIEW = %v", path)
		}
	})

	t.Run("in review to todo", func(t *testing.T) {
		path, err := applib.TransitionPath(ticket.StatusInReview, ticket.StatusToDo)
		if err != nil {
			t.Fatal(err)
		}
		if len(path) != 2 || path[0] != ticket.StatusInProgress || path[1] != ticket.StatusToDo {
			t.Fatalf("IN_REVIEW→TO_DO = %v", path)
		}
	})

	t.Run("backlog to in review", func(t *testing.T) {
		path, err := applib.TransitionPath(ticket.StatusBacklog, ticket.StatusInReview)
		if err != nil {
			t.Fatal(err)
		}
		want := []ticket.Status{ticket.StatusToDo, ticket.StatusInProgress, ticket.StatusInReview}
		if len(path) != len(want) {
			t.Fatalf("BACKLOG→IN_REVIEW = %v, want %v", path, want)
		}
		for i := range want {
			if path[i] != want[i] {
				t.Fatalf("BACKLOG→IN_REVIEW = %v, want %v", path, want)
			}
		}
	})

	t.Run("blocked to in review", func(t *testing.T) {
		path, err := applib.TransitionPath(ticket.StatusBlocked, ticket.StatusInReview)
		if err != nil {
			t.Fatal(err)
		}
		want := []ticket.Status{ticket.StatusToDo, ticket.StatusInProgress, ticket.StatusInReview}
		if len(path) != len(want) {
			t.Fatalf("BLOCKED→IN_REVIEW = %v, want %v", path, want)
		}
		for i := range want {
			if path[i] != want[i] {
				t.Fatalf("BLOCKED→IN_REVIEW = %v, want %v", path, want)
			}
		}
	})

	t.Run("backlog to blocked", func(t *testing.T) {
		path, err := applib.TransitionPath(ticket.StatusBacklog, ticket.StatusBlocked)
		if err != nil {
			t.Fatal(err)
		}
		want := []ticket.Status{ticket.StatusToDo, ticket.StatusBlocked}
		if len(path) != len(want) {
			t.Fatalf("BACKLOG→BLOCKED = %v, want %v", path, want)
		}
		for i := range want {
			if path[i] != want[i] {
				t.Fatalf("BACKLOG→BLOCKED = %v, want %v", path, want)
			}
		}
	})

	t.Run("terminal has no path", func(t *testing.T) {
		if _, err := applib.TransitionPath(ticket.StatusDone, ticket.StatusToDo); err == nil {
			t.Fatal("expected error for invalid path")
		}
	})
}

func TestAttemptIDFromPayload(t *testing.T) {
	payload, err := json.Marshal(applib.BuildExecutedPayload(ticketexecution.Attempt{ID: "att-xyz"}, "", nil))
	if err != nil {
		t.Fatal(err)
	}
	id, err := execpayload.AttemptID(payload)
	if err != nil {
		t.Fatal(err)
	}
	if id != "att-xyz" {
		t.Fatalf("id = %q, want att-xyz", id)
	}
}
