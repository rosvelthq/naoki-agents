package completiongate_test

import (
	"testing"

	"naokiagents/service/core/application/library/naokifile/completiongate"
	"naokiagents/service/core/domain/naokifile"
)

func TestDiffIncludesNaokifile(t *testing.T) {
	t.Parallel()
	if !completiongate.DiffIncludesNaokifile([]string{"src/main.go", ".naoki/NAOKIFILE"}) {
		t.Fatal("expected NAOKIFILE path to be detected")
	}
	if completiongate.DiffIncludesNaokifile([]string{"README.md"}) {
		t.Fatal("did not expect NAOKIFILE in unrelated paths")
	}
}

func TestGatesPassedRequiresBuild(t *testing.T) {
	t.Parallel()
	ok, reason := completiongate.GatesPassed(completiongate.Verification{
		DocumentHash: "abc",
		Validated:    true,
	})
	if ok || reason == "" {
		t.Fatalf("expected build requirement, got ok=%v reason=%q", ok, reason)
	}
}

// SMOKE cannot run yet, so a CHECK script must not hold the gate shut. The
// requirement is real but dormant: it returns with naokifile.IsImplemented, and
// this test flips with it rather than encoding today's limitation as the rule.
func TestGatesPassedTracksSmokeAvailability(t *testing.T) {
	t.Parallel()
	ok, reason := completiongate.GatesPassed(completiongate.Verification{
		DocumentHash:   "abc",
		Validated:      true,
		BuildPassed:    true,
		HasCheckScript: true,
		SmokePassed:    false,
	})
	if naokifile.IsImplemented(naokifile.OperationSmoke) {
		if ok {
			t.Fatal("SMOKE runs now, so CHECK must require a green SMOKE")
		}
		return
	}
	if !ok {
		t.Fatalf("SMOKE is unrunnable; demanding it traps the agent: %q", reason)
	}
}

func TestEvaluateUnchangedPasses(t *testing.T) {
	t.Parallel()
	st := completiongate.Evaluate(false, completiongate.Verification{})
	if !st.Passed || st.NaokifileChanged {
		t.Fatalf("unexpected status: %+v", st)
	}
}

func TestEvaluateChangedRequiresVerification(t *testing.T) {
	t.Parallel()
	st := completiongate.Evaluate(true, completiongate.Verification{DocumentHash: "deadbeef"})
	if st.Passed || !st.NaokifileChanged {
		t.Fatalf("expected blocked gate, got %+v", st)
	}
}

func TestDoneAllowedWhenGateSatisfied(t *testing.T) {
	t.Parallel()
	v := completiongate.Verification{
		DocumentHash: "abc",
		Validated:    true,
		BuildPassed:  true,
	}
	if !completiongate.DoneAllowed(true, v) {
		t.Fatal("expected done allowed when build gate passes")
	}
}
