package ticket_test

import (
	"testing"

	"naokiagents/service/core/domain/ticket"
)

func TestNormalizeVerdict(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name     string
		verdict  ticket.EvaluationVerdict
		conf     int
		want     ticket.EvaluationVerdict
	}{
		{"E-192-01 heavy execute high conf", ticket.VerdictExecute, 90, ticket.VerdictExecute},
		{"decompose high conf", ticket.VerdictDecompose, 90, ticket.VerdictDecompose},
		{"decompose low conf", ticket.VerdictDecompose, 40, ticket.VerdictAmbiguous},
		{"unworkable high conf", ticket.VerdictUnworkable, 90, ticket.VerdictUnworkable},
		{"unworkable low conf", ticket.VerdictUnworkable, 40, ticket.VerdictAmbiguous},
	}
	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := ticket.NormalizeVerdict(tc.verdict, tc.conf, ticket.DefaultAmbiguityThreshold)
			if got != tc.want {
				t.Fatalf("got %q want %q", got, tc.want)
			}
		})
	}
}

func TestParseEvaluationVerdict_LegacyAliases(t *testing.T) {
	t.Parallel()
	got, err := ticket.ParseEvaluationVerdict("MEDIUM_OR_LOWER")
	if err != nil || got != ticket.VerdictExecute {
		t.Fatalf("MEDIUM_OR_LOWER: got %q err=%v", got, err)
	}
	got, err = ticket.ParseEvaluationVerdict("COMPLEX")
	if err != nil || got != ticket.VerdictDecompose {
		t.Fatalf("COMPLEX: got %q err=%v", got, err)
	}
}

func TestVerdictImpliesDecomposition(t *testing.T) {
	t.Parallel()
	if !ticket.VerdictImpliesDecomposition(ticket.VerdictDecompose) {
		t.Fatal("DECOMPOSE must imply decomposition")
	}
	if ticket.VerdictImpliesDecomposition(ticket.VerdictExecute) {
		t.Fatal("EXECUTE must not imply decomposition")
	}
}
