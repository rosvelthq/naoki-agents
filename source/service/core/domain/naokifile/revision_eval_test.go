package naokifile

import (
	"testing"
	"time"
)

func TestProposalDecide(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 7, 22, 12, 0, 0, 0, time.UTC)
	r := &Revision{ProposalState: ProposalStateProposed}
	if err := r.DecideProposal(ProposalStateAccepted, "acct-1", now); err != nil {
		t.Fatalf("accept: %v", err)
	}
	if r.ProposalState != ProposalStateAccepted || r.DecidedByAccountID != "acct-1" || r.DecidedAt == nil {
		t.Fatalf("unexpected revision after accept: %+v", r)
	}
	if err := r.DecideProposal(ProposalStateRejected, "acct-2", now); err != ErrInvalidProposalTransition {
		t.Fatalf("terminal accept must not reject: %v", err)
	}
}

func TestEvaluationTransitions(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 7, 22, 12, 0, 0, 0, time.UTC)
	e := &Evaluation{State: EvaluationStateQueued, Sequence: 0}
	if err := TransitionEvaluation(e, EvaluationStateQueued, EvaluationStateRunning, 0, now); err != nil {
		t.Fatalf("queued→running: %v", err)
	}
	if e.State != EvaluationStateRunning || e.Sequence != 1 || e.StartedAt == nil {
		t.Fatalf("unexpected after start: %+v", e)
	}
	if err := TransitionEvaluation(e, EvaluationStateRunning, EvaluationStateReady, 1, now); err != nil {
		t.Fatalf("running→ready: %v", err)
	}
	if !e.State.IsTerminal() || e.FinishedAt == nil {
		t.Fatalf("ready should finish: %+v", e)
	}
	if err := TransitionEvaluation(e, EvaluationStateReady, EvaluationStateRunning, 2, now); err != ErrInvalidEvaluationTransition {
		t.Fatalf("terminal must not return to running: %v", err)
	}
}

func TestEvaluationCancelRequested(t *testing.T) {
	t.Parallel()
	now := time.Now().UTC()
	e := &Evaluation{State: EvaluationStateRunning, Sequence: 3}
	if err := TransitionEvaluation(e, EvaluationStateRunning, EvaluationStateCancelRequested, 3, now); err != nil {
		t.Fatalf("cancel request: %v", err)
	}
	if err := TransitionEvaluation(e, EvaluationStateCancelRequested, EvaluationStateCancelled, 4, now); err != nil {
		t.Fatalf("cancel complete: %v", err)
	}
	if e.CancelledAt == nil || e.State != EvaluationStateCancelled {
		t.Fatalf("cancel timestamps: %+v", e)
	}
}

func TestEvaluationSequenceMismatch(t *testing.T) {
	t.Parallel()
	e := &Evaluation{State: EvaluationStateQueued, Sequence: 2}
	if err := TransitionEvaluation(e, EvaluationStateQueued, EvaluationStateRunning, 1, time.Now().UTC()); err != ErrInvalidEvaluationTransition {
		t.Fatalf("want sequence mismatch, got %v", err)
	}
}

func TestIsReady_D_NFL_06(t *testing.T) {
	t.Parallel()
	base := ReadyDerivationInput{
		HeadValid:         true,
		ImageSucceeded:    true,
		IdentityUnchanged: true,
		HasAnyDocument:    true,
	}
	withCheck := base
	withCheck.HasCheckScript = true
	withCheck.SmokePassed = true
	if !IsReady(withCheck) {
		t.Fatal("check+passed should be ready")
	}
	withCheck.SmokePassed = false
	if IsReady(withCheck) {
		t.Fatal("check without passed must not be ready")
	}
	noCheck := base
	noCheck.HasCheckScript = false
	noCheck.SmokeNotConfigured = true
	if !IsReady(noCheck) {
		t.Fatal("no check + not_configured should be ready")
	}
	stale := withCheck
	stale.SmokePassed = true
	stale.IdentityUnchanged = false
	if IsReady(stale) {
		t.Fatal("identity change must not be ready")
	}
}

func TestDeriveOverall(t *testing.T) {
	t.Parallel()
	if got := DeriveOverall(ReadyDerivationInput{}); got != OverallMissing {
		t.Fatalf("empty → MISSING, got %s", got)
	}
	readyIn := ReadyDerivationInput{
		HasAnyDocument: true, HeadValid: true, ImageSucceeded: true,
		HasCheckScript: true, SmokePassed: true, IdentityUnchanged: true,
	}
	if got := DeriveOverall(readyIn); got != OverallReady {
		t.Fatalf("ready → READY, got %s", got)
	}
	if got := DeriveRequiredAction(OverallReady, readyIn); got != ActionNone {
		t.Fatalf("ready action → NONE, got %s", got)
	}
	draft := ReadyDerivationInput{HasAnyDocument: true, HasDraftHead: true, HeadValid: true}
	if got := DeriveOverall(draft); got != OverallDraft {
		t.Fatalf("draft → DRAFT, got %s", got)
	}
	if got := DeriveRequiredAction(OverallDraft, draft); got != ActionEvaluate {
		t.Fatalf("draft action → EVALUATE, got %s", got)
	}
}
