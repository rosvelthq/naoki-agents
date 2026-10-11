// Package naokifilepromotion holds the single definition of "is this revision
// promotable".
//
// It is shared on purpose: the Lab snapshot uses it to decide whether Publish is
// enabled, and the promote usecase uses it to enforce the same rule. When the
// two drifted apart the button was simply dead — the read path had no way to
// report READY, so it never did.
package naokifilepromotion

import (
	"errors"
	"fmt"

	"naokiagents/service/core/domain/naokifile"
)

var (
	ErrNotHeadRevision = errors.New("revision is not the current head")
	ErrNotReady        = errors.New("revision is not ready for promotion")
)

// AssertPromotable verifies the revision is current head with successful BUILD (+ SMOKE when CHECK exists).
func AssertPromotable(rev *naokifile.Revision, head *naokifile.Head, evals []naokifile.Evaluation, parsed naokifile.Naokifile) error {
	if rev == nil {
		return fmt.Errorf("revision not found")
	}
	if head == nil || head.HeadRevisionID != rev.ID {
		return ErrNotHeadRevision
	}
	if err := naokifile.Validate(parsed); err != nil {
		return fmt.Errorf("invalid naokifile: %w", err)
	}
	buildReady := false
	smokeReady := !HasCheck(parsed)
	for i := range evals {
		ev := evals[i]
		if ev.RevisionID != rev.ID {
			continue
		}
		if ev.Operation == naokifile.OperationBuild && ev.State == naokifile.EvaluationStateReady {
			buildReady = true
		}
		if ev.Operation == naokifile.OperationSmoke && ev.State == naokifile.EvaluationStateReady {
			smokeReady = true
		}
	}
	if !buildReady || !smokeReady {
		return ErrNotReady
	}
	return nil
}

// HasCheck reports whether the document defines a CHECK workflow, which is what
// makes a successful SMOKE a precondition for promotion.
func HasCheck(nf naokifile.Naokifile) bool {
	for _, op := range naokifile.SupportedOperations(nf) {
		if op == naokifile.OperationSmoke {
			return true
		}
	}
	return false
}

func HeadBranch(revisionID string) string {
	short := revisionID
	if len(short) > 8 {
		short = short[:8]
	}
	return "naoki/naokifile/" + short
}
