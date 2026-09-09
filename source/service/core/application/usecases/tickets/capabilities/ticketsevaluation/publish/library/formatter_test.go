package library

import (
	"strings"
	"testing"

	evallib "naokiagents/service/core/application/usecases/tickets/capabilities/ticketsevaluation/library"
	"naokiagents/service/core/domain/ticket"
)

func TestMarker_ContainsLogAndJob(t *testing.T) {
	m := Marker("log-1", "job-123")
	if m != "<!-- nkjob:log-1@job-123 -->" {
		t.Errorf("marker = %q", m)
	}
	if !strings.HasPrefix(m, MarkerPrefix) {
		t.Errorf("marker missing prefix: %q", m)
	}
}

func TestHasMarkerForJob(t *testing.T) {
	body := "<!-- nkjob:log-7@job-7 -->\n### whatever"
	if !HasMarkerForJob(body, "job-7") {
		t.Error("expected body to carry job-7 marker")
	}
	if HasMarkerForJob(body, "job-99") {
		t.Error("unrelated job marker must not match")
	}
	if !HasMarkerForJob("<!-- naoki-evaluation:job-7 -->\nlegacy", "job-7") {
		t.Error("legacy marker must still match")
	}
	if HasMarkerForJob("no marker at all", "job-7") {
		t.Error("unmarked body must not match")
	}
}

func TestFormat_Golden(t *testing.T) {
	in := FormatInput{
		JobLogID: "log-1",
		JobID:    "job-1",
		RepoKeys: []string{"octocat/hello"},
		Tickets: []evallib.TicketEvaluation{{
			TicketID: "tk-1", Effort: ticket.EffortModerate, Verdict: ticket.VerdictExecute, Confidence: 85,
			Summary: "1. Add CRUD endpoints\n2. Wire up the UI",
		}},
	}
	got := Format("Make the thing", in)

	wantSubstrings := []string{
		Marker("log-1", "job-1"),
		"### Naoki Evaluation — Make the thing",
		"**Effort:** MODERATE",
		"**Confidence:** 85/100",
		"1. Add CRUD endpoints",
		"**Repositories inspected**",
		"- octocat/hello",
		"_Posted by naoki[bot] • job job-1_",
	}
	for _, s := range wantSubstrings {
		if !strings.Contains(got, s) {
			t.Errorf("output missing %q\n---\n%s", s, got)
		}
	}
	if !strings.HasPrefix(got, Marker("log-1", "job-1")) {
		t.Errorf("marker must be first line; got: %q", strings.SplitN(got, "\n", 2)[0])
	}
}

func TestFormat_RepoKeysSorted(t *testing.T) {
	in := FormatInput{
		JobLogID: "log-2",
		JobID:    "job-2",
		RepoKeys: []string{"zz/last", "aa/first"},
		Tickets: []evallib.TicketEvaluation{{
			TicketID: "tk-1", Effort: ticket.EffortLight, Verdict: ticket.VerdictExecute, Confidence: 90, Summary: "x",
		}},
	}
	got := Format("T", in)
	if strings.Index(got, "aa/first") > strings.Index(got, "zz/last") {
		t.Errorf("repos must be sorted; got: %s", got)
	}
}

func TestFormat_TruncatesOversizedSummary(t *testing.T) {
	huge := strings.Repeat("a", maxSummaryChars+200)
	in := FormatInput{
		JobLogID: "log-4",
		JobID:    "job-4",
		Tickets: []evallib.TicketEvaluation{{
			TicketID: "tk-1", Effort: ticket.EffortModerate, Verdict: ticket.VerdictExecute, Confidence: 80, Summary: huge,
		}},
	}
	got := Format("T", in)
	if !strings.Contains(got, "…") {
		t.Error("expected truncation ellipsis")
	}
}

func TestFormat_EmptyTickets(t *testing.T) {
	in := FormatInput{JobLogID: "log-5", JobID: "job-5"}
	got := Format("T", in)
	if !strings.Contains(got, "No ticket evaluation") {
		t.Errorf("empty tickets note missing:\n%s", got)
	}
}
