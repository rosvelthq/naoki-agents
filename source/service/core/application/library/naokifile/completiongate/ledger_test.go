package completiongate_test

import (
	"testing"

	"naokiagents/service/core/application/library/naokifile/completiongate"
)

func TestLedgerRecordsPerWorkspace(t *testing.T) {
	t.Parallel()
	l := completiongate.NewLedger()
	l.RecordValidated("api", "hash-1", false)
	l.RecordBuild("api", "hash-1", true)
	l.RecordValidated("web", "hash-2", false)

	if v := l.Verification("api"); !v.Validated || !v.BuildPassed {
		t.Fatalf("api verification = %+v", v)
	}
	if v := l.Verification("web"); v.BuildPassed {
		t.Fatal("a build in one workspace must not vouch for another")
	}
}

// The pin is the point: re-editing the file after a green BUILD must invalidate
// it, or an agent could validate, break the document, and still pass the gate.
func TestLedgerDropsEvidenceWhenDocumentChanges(t *testing.T) {
	t.Parallel()
	l := completiongate.NewLedger()
	l.RecordValidated("api", "hash-1", false)
	l.RecordBuild("api", "hash-1", true)

	l.RecordValidated("api", "hash-2", false)

	v := l.Verification("api")
	if v.DocumentHash != "hash-2" {
		t.Fatalf("ledger should track the newest document, got %q", v.DocumentHash)
	}
	if v.BuildPassed {
		t.Fatal("a BUILD over the previous bytes must not carry over")
	}
	if completiongate.DoneAllowed(true, v) {
		t.Fatal("gate must block until the new document is built")
	}
}

func TestLedgerFailedBuildBlocksGate(t *testing.T) {
	t.Parallel()
	l := completiongate.NewLedger()
	l.RecordValidated("api", "hash-1", false)
	l.RecordBuild("api", "hash-1", false)

	if completiongate.DoneAllowed(true, l.Verification("api")) {
		t.Fatal("a failed BUILD must not satisfy the gate")
	}
}

func TestLedgerZeroValueBlocksGate(t *testing.T) {
	t.Parallel()
	l := completiongate.NewLedger()
	if completiongate.DoneAllowed(true, l.Verification("never-touched")) {
		t.Fatal("an unverified workspace must not pass the gate")
	}
}

// A nil ledger is what non-execution callers pass; recording must not panic.
func TestNilLedgerIsInert(t *testing.T) {
	t.Parallel()
	var l *completiongate.Ledger
	l.RecordValidated("api", "hash-1", true)
	l.RecordBuild("api", "hash-1", true)
	l.RecordSmoke("api", "hash-1", true)
	if v := l.Verification("api"); v.Validated {
		t.Fatalf("nil ledger must stay empty, got %+v", v)
	}
}
