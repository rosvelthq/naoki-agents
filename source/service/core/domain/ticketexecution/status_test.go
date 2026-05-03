package ticketexecution_test

import (
	"testing"

	"naokiagents/service/core/domain/ticketexecution"
)

func TestStatusIsValid(t *testing.T) {
	cases := []struct {
		in   ticketexecution.Status
		want bool
	}{
		{ticketexecution.StatusRunning, true},
		{ticketexecution.StatusSucceeded, true},
		{ticketexecution.StatusFailed, true},
		{ticketexecution.StatusAborted, true},
		{ticketexecution.StatusGaveUp, true},
		{ticketexecution.Status(""), false},
		{ticketexecution.Status("OTHER"), false},
	}
	for _, c := range cases {
		if got := c.in.IsValid(); got != c.want {
			t.Errorf("Status(%q).IsValid() = %v, want %v", c.in, got, c.want)
		}
	}
}

func TestStatusIsTerminal(t *testing.T) {
	cases := []struct {
		in   ticketexecution.Status
		want bool
	}{
		{ticketexecution.StatusRunning, false},
		{ticketexecution.StatusSucceeded, true},
		{ticketexecution.StatusFailed, true},
		{ticketexecution.StatusAborted, true},
		{ticketexecution.StatusGaveUp, true},
		{ticketexecution.Status("OTHER"), false},
	}
	for _, c := range cases {
		if got := c.in.IsTerminal(); got != c.want {
			t.Errorf("Status(%q).IsTerminal() = %v, want %v", c.in, got, c.want)
		}
	}
}
