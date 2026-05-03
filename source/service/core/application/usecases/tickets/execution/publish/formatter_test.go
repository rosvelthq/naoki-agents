package publish

import (
	"strings"
	"testing"
	"time"

	"naokiagents/service/core/domain/ticketexecution"
)

func fmtAttempt(status ticketexecution.Status) ticketexecution.Attempt {
	completed := time.Date(2026, 4, 30, 12, 0, 0, 0, time.UTC)
	return ticketexecution.Attempt{
		ID:             "att-x",
		TicketID:       "t-x",
		Status:         status,
		IterationCount: 3,
		TokensUsed:     999,
		CostUSD:        0.01,
		CompletedAt:    &completed,
	}
}

func TestFormatTrackerComment_MarkerFirst(t *testing.T) {
	att := fmtAttempt(ticketexecution.StatusSucceeded)
	att.ID = "att-marker"
	body := FormatTrackerComment(att, "", nil)
	if !strings.HasPrefix(body, Marker("att-marker")) {
		t.Errorf("marker not first line:\n%s", body)
	}
}

func TestFormatTrackerComment_SinglePR(t *testing.T) {
	att := fmtAttempt(ticketexecution.StatusSucceeded)
	prs := []PRRef{{RepoKey: "acme/repo", Number: 7, URL: "https://github.com/acme/repo/pull/7"}}
	body := FormatTrackerComment(att, "", prs)
	if !strings.Contains(body, "**Pull request:** https://github.com/acme/repo/pull/7") {
		t.Errorf("single PR: body missing pull-request line:\n%s", body)
	}
	if strings.Contains(body, "**Pull requests:**") {
		t.Errorf("single PR: should not use list format:\n%s", body)
	}
}

func TestFormatTrackerComment_TwoPRs_ListsBoth(t *testing.T) {
	att := fmtAttempt(ticketexecution.StatusSucceeded)
	prs := []PRRef{
		{RepoKey: "acme/repo-a", Number: 11, URL: "https://github.com/acme/repo-a/pull/11"},
		{RepoKey: "acme/repo-b", Number: 22, URL: "https://github.com/acme/repo-b/pull/22"},
	}
	body := FormatTrackerComment(att, "", prs)
	if !strings.Contains(body, "**Pull requests:**") {
		t.Errorf("two PRs: body missing list header:\n%s", body)
	}
	if !strings.Contains(body, "acme/repo-a#11") || !strings.Contains(body, "acme/repo-b#22") {
		t.Errorf("two PRs: body missing PR entries:\n%s", body)
	}
	if strings.Contains(body, "No PR created") {
		t.Errorf("two PRs: body should not contain 'No PR created':\n%s", body)
	}
}

// TestFormatTrackerComment_NoPRs_Succeeded covers an IMPLEMENTATION attempt
// that succeeded but produced no delta (e.g. agent mistakenly called done with
// no code changes).
func TestFormatTrackerComment_NoPRs_Succeeded(t *testing.T) {
	att := fmtAttempt(ticketexecution.StatusSucceeded)
	body := FormatTrackerComment(att, "", nil)
	if !strings.Contains(body, "No PR created") {
		t.Errorf("succeeded+noPRs: body missing 'No PR created' line:\n%s", body)
	}
}

// TestFormatTrackerComment_NoPRs_NonSucceeded covers a gave-up attempt —
// no PR was opened and no "No PR created" line should appear (the stop reason
// already explains the outcome).
func TestFormatTrackerComment_NoPRs_NonSucceeded(t *testing.T) {
	att := fmtAttempt(ticketexecution.StatusGaveUp)
	body := FormatTrackerComment(att, "", nil)
	if strings.Contains(body, "No PR created") {
		t.Errorf("gave-up: body should not contain 'No PR created':\n%s", body)
	}
}

// TestFormatTrackerComment_DirtyWarning verifies that a dirty-tree warning
// appended to FinalMessage by the process step passes through to the rendered
// comment verbatim.
func TestFormatTrackerComment_DirtyWarning_InBody(t *testing.T) {
	att := fmtAttempt(ticketexecution.StatusSucceeded)
	warning := "WARNING [repo-a]: agent called done with uncommitted changes; these will not ship."
	body := FormatTrackerComment(att, warning, nil)
	if !strings.Contains(body, warning) {
		t.Errorf("dirty warning not in body:\n%s", body)
	}
}

// TestFormatTrackerComment_InvestigationAttempt covers the INVESTIGATION
// path: the attempt succeeds but no workspace produced code, so 0 PRs are
// listed. The footer (iterations/tokens/cost) must still be present.
func TestFormatTrackerComment_InvestigationAttempt_FooterPresent(t *testing.T) {
	att := fmtAttempt(ticketexecution.StatusSucceeded)
	att.IterationCount = 5
	att.TokensUsed = 1234
	att.CostUSD = 0.123
	body := FormatTrackerComment(att, "My investigation answer.", nil)
	if !strings.Contains(body, "5 iterations") {
		t.Errorf("footer missing iterations:\n%s", body)
	}
	if !strings.Contains(body, "1234 tokens") {
		t.Errorf("footer missing tokens:\n%s", body)
	}
	if !strings.Contains(body, "$0.1230") {
		t.Errorf("footer missing cost:\n%s", body)
	}
	if !strings.Contains(body, "My investigation answer.") {
		t.Errorf("final message not in body:\n%s", body)
	}
}
