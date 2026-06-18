package library

import (
	"strings"
	"testing"

	"naokiagents/service/core/domain/ticket"
)

func TestParseEvaluation_RejectsLegacyVerdictCOMPLEX(t *testing.T) {
	t.Parallel()
	raw := `{"tickets":[{"ticket_id":"t-1","effort":"MODERATE","verdict":"COMPLEX","confidence":90,"summary":"plan","reasoning":"why"}]}`
	_, err := ParseEvaluation(raw, []string{"t-1"})
	if err == nil {
		t.Fatal("expected error for legacy verdict COMPLEX in new payload")
	}
}

func TestParseEvaluation_HeroVHS_Execute(t *testing.T) {
	t.Parallel()
	raw := `{"tickets":[{"ticket_id":"t-1","effort":"MODERATE","verdict":"EXECUTE","confidence":90,"summary":"Build retro landing hero in one page component.","reasoning":"Single UI surface in one repo."}]}`
	got, err := ParseEvaluation(raw, []string{"t-1"})
	if err != nil {
		t.Fatal(err)
	}
	if got[0].Verdict != ticket.VerdictExecute || got[0].Effort != ticket.EffortModerate {
		t.Fatalf("got %+v", got[0])
	}
}

func TestParseEvaluation_EpicMultiModule_Decompose(t *testing.T) {
	t.Parallel()
	raw := `{"tickets":[{"ticket_id":"t-1","effort":"HEAVY","verdict":"DECOMPOSE","confidence":88,"summary":"Split auth, billing, and admin modules.","reasoning":"Independent modules with separate owners."}]}`
	got, err := ParseEvaluation(raw, []string{"t-1"})
	if err != nil {
		t.Fatal(err)
	}
	if got[0].Verdict != ticket.VerdictDecompose {
		t.Fatalf("verdict = %q", got[0].Verdict)
	}
}

func TestSubmitEvaluationSchema_NoBlockedVerdict(t *testing.T) {
	t.Parallel()
	schema := SubmitEvaluationSchema()
	body := string(schema.Schema)
	if strings.Contains(body, `"BLOCKED"`) {
		t.Fatalf("schema must not include BLOCKED verdict: %s", body)
	}
	for _, v := range []string{"EXECUTE", "DECOMPOSE", "AMBIGUOUS", "UNWORKABLE"} {
		if !strings.Contains(body, v) {
			t.Fatalf("schema missing verdict %q", v)
		}
	}
}
