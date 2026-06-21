package library_test

import (
	"strings"
	"testing"

	codereviewlib "naokiagents/service/core/application/usecases/tickets/capabilities/codereview/library"
	publib "naokiagents/service/core/application/usecases/tickets/capabilities/codereview/publish/library"
	"naokiagents/service/core/domain/codereview"
)

func TestFormatReviewBody_Reject_NoReexecutionCopy(t *testing.T) {
	body := publib.FormatReviewBody(40, codereview.VerdictReject, codereviewlib.ReviewOutput{}, false)
	if strings.Contains(body, "re-execution") {
		t.Fatalf("reject body must not promise re-execution: %s", body)
	}
	if !strings.Contains(body, "manual follow-up") {
		t.Fatalf("reject body should mention manual follow-up: %s", body)
	}
}

func TestFormatReviewBody_Approve_AutoMergeOff(t *testing.T) {
	body := publib.FormatReviewBody(90, codereview.VerdictApprove, codereviewlib.ReviewOutput{}, false)
	if strings.Contains(body, "Attempting to merge") {
		t.Fatalf("approve without auto-merge must not mention attempting merge: %s", body)
	}
	if !strings.Contains(body, "manual merge") {
		t.Fatalf("approve without auto-merge should mention manual merge: %s", body)
	}
}

func TestFormatReviewBody_Approve_AutoMergeOn(t *testing.T) {
	body := publib.FormatReviewBody(90, codereview.VerdictApprove, codereviewlib.ReviewOutput{}, true)
	if !strings.Contains(body, "Attempting to merge") {
		t.Fatalf("approve with auto-merge should mention attempting merge: %s", body)
	}
}

func TestFormatMergeFailedNote_IncludesError(t *testing.T) {
	body := publib.FormatMergeFailedNote("job-1", "org/repo", 7, errTest("blocked"))
	if !strings.Contains(body, "merge failed") || !strings.Contains(body, "blocked") {
		t.Fatalf("body = %q", body)
	}
	if !strings.Contains(body, publib.MergeFailedMarkerID("job-1")) {
		t.Fatalf("body should include merge-failed marker key: %q", body)
	}
}

type errTest string

func (e errTest) Error() string { return string(e) }
