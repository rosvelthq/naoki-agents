package library_test

import (
	"strings"
	"testing"

	execpayload "naokiagents/service/core/application/library/ticketeventappend/executed"
	applib "naokiagents/service/core/application/usecases/tickets/capabilities/ticketsexecution/apply/library"
	"naokiagents/service/core/domain/ticketexecution"
)

func TestBuildExecutedPayload_Succeeded_NoFailureMessage(t *testing.T) {
	att := ticketexecution.Attempt{
		ID:             "att-1",
		Status:         ticketexecution.StatusSucceeded,
		StoppedReason:  ticketexecution.StoppedReasonDone,
		IterationCount: 2,
		TokensUsed:     100,
		CostUSD:        0.01,
	}
	prs := []execpayload.PullRequestRef{{
		RepoKey: "acme/repo",
		Number:  7,
		URL:     "https://github.com/acme/repo/pull/7",
	}}
	p := applib.BuildExecutedPayload(att, "implemented hero section", prs)

	if p.FailureMessage != "" {
		t.Fatalf("FailureMessage = %q, want empty on success", p.FailureMessage)
	}
	if !strings.Contains(p.DisplayMessage, "implemented hero section") {
		t.Fatalf("display = %q", p.DisplayMessage)
	}
	if strings.Contains(p.DisplayMessage, "https://github.com/acme/repo/pull/7") {
		t.Fatalf("display must not repeat PR url: %q", p.DisplayMessage)
	}
	if strings.Contains(p.DisplayMessage, "Stop reason") {
		t.Fatalf("display must not repeat stopped_reason: %q", p.DisplayMessage)
	}
	if p.TechnicalMessage != "" {
		t.Fatalf("technical should be empty (metrics in JSON): %q", p.TechnicalMessage)
	}
	if len(p.PullRequests) != 1 || p.PullRequests[0].Number != 7 {
		t.Fatalf("pull_requests = %+v", p.PullRequests)
	}
}

func TestBuildExecutedPayload_Failed_SetsFailureMessage(t *testing.T) {
	att := ticketexecution.Attempt{
		ID:            "att-2",
		Status:        ticketexecution.StatusFailed,
		StoppedReason: ticketexecution.StoppedReasonProviderError,
	}
	p := applib.BuildExecutedPayload(att, "provider timeout", nil)

	if p.FailureMessage != "provider timeout" {
		t.Fatalf("FailureMessage = %q", p.FailureMessage)
	}
	if p.FailureMessage == "" || !strings.Contains(p.DisplayMessage, "provider timeout") {
		t.Fatalf("display = %q", p.DisplayMessage)
	}
}
