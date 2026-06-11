package helpers_test

import (
	"testing"

	helpers "naokiagents/service/core/application/services/ticketmove/library"
	"naokiagents/service/core/domain/ticket"
)

func TestCanCascadeUnblock_AllowList(t *testing.T) {
	dep := ticket.AgenticDependency
	pro := ticket.AgenticProactive
	tests := []struct {
		name string
		t    ticket.Ticket
		want bool
	}{
		{"nil agentic", ticket.Ticket{Status: ticket.StatusBlocked}, false},
		{"ambiguous", ticket.Ticket{Status: ticket.StatusBlocked, Agentic: ptr(ticket.AgenticAmbiguous)}, false},
		{"dependency", ticket.Ticket{Status: ticket.StatusBlocked, Agentic: &dep}, true},
		{"proactive", ticket.Ticket{Status: ticket.StatusBlocked, Agentic: &pro}, true},
	}
	for _, tc := range tests {
		if got := helpers.CanCascadeUnblock(&tc.t); got != tc.want {
			t.Fatalf("%s: got %v want %v", tc.name, got, tc.want)
		}
	}
}

func ptr(a ticket.Agentic) *ticket.Agentic { return &a }

func TestCascadeBlockAgentic(t *testing.T) {
	dep := ticket.AgenticDependency
	pro := ticket.AgenticProactive
	if got := helpers.CascadeBlockAgentic(&ticket.Ticket{Agentic: &dep}); got == nil || *got != dep {
		t.Fatalf("dependency: got %v", got)
	}
	if got := helpers.CascadeBlockAgentic(&ticket.Ticket{Agentic: &pro}); got == nil || *got != pro {
		t.Fatalf("proactive: got %v", got)
	}
	if got := helpers.CascadeBlockAgentic(&ticket.Ticket{Agentic: ptr(ticket.AgenticAmbiguous)}); got != nil {
		t.Fatalf("ambiguous: got %v want nil", got)
	}
	if got := helpers.CascadeBlockAgentic(&ticket.Ticket{}); got != nil {
		t.Fatalf("nil: got %v", got)
	}
}
