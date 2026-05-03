package ticketdecomposition_test

import (
	"testing"

	"naokiagents/service/core/domain/ticketdecomposition"
)

func TestSourceIsValid(t *testing.T) {
	cases := []struct {
		in   ticketdecomposition.Source
		want bool
	}{
		{ticketdecomposition.SourceAutomated, true},
		{ticketdecomposition.SourceManual, true},
		{ticketdecomposition.Source(""), false},
		{ticketdecomposition.Source("OTHER"), false},
	}
	for _, c := range cases {
		if got := c.in.IsValid(); got != c.want {
			t.Errorf("Source(%q).IsValid() = %v, want %v", c.in, got, c.want)
		}
	}
}
