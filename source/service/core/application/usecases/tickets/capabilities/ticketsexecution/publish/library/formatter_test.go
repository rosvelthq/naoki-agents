package library_test

import (
	"strings"
	"testing"
	"time"

	publishlib "naokiagents/service/core/application/usecases/tickets/capabilities/ticketsexecution/publish/library"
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

func TestFormatEventDisplay_AgentSummaryOnly(t *testing.T) {
	att := fmtAttempt(ticketexecution.StatusSucceeded)
	att.StoppedReason = ticketexecution.StoppedReasonDone
	prs := []publishlib.PRRef{{RepoKey: "acme/repo", Number: 7, URL: "https://github.com/acme/repo/pull/7"}}
	body := publishlib.FormatEventDisplay(att, "implemented hero section", prs)
	if body != "implemented hero section" {
		t.Fatalf("body = %q, want agent summary only", body)
	}
}

func TestFormatTrackerComment_MarkerFirst(t *testing.T) {
	att := fmtAttempt(ticketexecution.StatusSucceeded)
	att.ID = "att-marker"
	body := publishlib.FormatTrackerComment("log-1", "job-1", att, "", nil)
	if !strings.HasPrefix(body, publishlib.Marker("log-1", "job-1")) {
		t.Errorf("marker not first line:\n%s", body)
	}
}

func TestFormatTrackerComment_SinglePR(t *testing.T) {
	att := fmtAttempt(ticketexecution.StatusSucceeded)
	prs := []publishlib.PRRef{{RepoKey: "acme/repo", Number: 7, URL: "https://github.com/acme/repo/pull/7"}}
	body := publishlib.FormatTrackerComment("log-1", "job-1", att, "", prs)
	if !strings.Contains(body, "**Pull request:** https://github.com/acme/repo/pull/7") {
		t.Errorf("single PR: body missing pull-request line:\n%s", body)
	}
	if strings.Contains(body, "**Pull requests:**") {
		t.Errorf("single PR: should not use list format:\n%s", body)
	}
}

func TestFormatTrackerComment_TwoPRs_ListsBoth(t *testing.T) {
	att := fmtAttempt(ticketexecution.StatusSucceeded)
	prs := []publishlib.PRRef{
		{RepoKey: "acme/repo-a", Number: 11, URL: "https://github.com/acme/repo-a/pull/11"},
		{RepoKey: "acme/repo-b", Number: 22, URL: "https://github.com/acme/repo-b/pull/22"},
	}
	body := publishlib.FormatTrackerComment("log-1", "job-1", att, "", prs)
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

func TestFormatTrackerComment_NoPRs_Succeeded(t *testing.T) {
	att := fmtAttempt(ticketexecution.StatusSucceeded)
	body := publishlib.FormatTrackerComment("log-1", "job-1", att, "", nil)
	if !strings.Contains(body, "No PR created") {
		t.Errorf("succeeded+noPRs: body missing 'No PR created' line:\n%s", body)
	}
}

func TestFormatTrackerComment_NoPRs_NonSucceeded(t *testing.T) {
	att := fmtAttempt(ticketexecution.StatusGaveUp)
	body := publishlib.FormatTrackerComment("log-1", "job-1", att, "", nil)
	if strings.Contains(body, "No PR created") {
		t.Errorf("gave-up: body should not contain 'No PR created':\n%s", body)
	}
}

func TestFormatTrackerComment_DirtyWarning_InBody(t *testing.T) {
	att := fmtAttempt(ticketexecution.StatusSucceeded)
	warning := "WARNING [repo-a]: agent called done with uncommitted changes; these will not ship."
	body := publishlib.FormatTrackerComment("log-1", "job-1", att, warning, nil)
	if !strings.Contains(body, warning) {
		t.Errorf("dirty warning not in body:\n%s", body)
	}
}

func TestFormatTrackerComment_InvestigationAttempt_FooterPresent(t *testing.T) {
	att := fmtAttempt(ticketexecution.StatusSucceeded)
	att.IterationCount = 5
	att.TokensUsed = 1234
	att.CostUSD = 0.123
	body := publishlib.FormatTrackerComment("log-1", "job-1", att, "My investigation answer.", nil)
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
