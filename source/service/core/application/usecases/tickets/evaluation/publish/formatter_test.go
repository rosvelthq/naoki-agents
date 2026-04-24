package publish

import (
	"strings"
	"testing"

	processevaluation "naokiagents/service/core/application/usecases/tickets/evaluation/process"
	"naokiagents/service/core/domain/ticket"
)

func TestMarker_ContainsJobID(t *testing.T) {
	m := Marker("job-123")
	if !strings.Contains(m, "job-123") {
		t.Errorf("marker missing job ID: %q", m)
	}
	if !strings.HasPrefix(m, MarkerPrefix) {
		t.Errorf("marker missing prefix: %q", m)
	}
}

func TestHasMarkerForJob(t *testing.T) {
	body := "<!-- naoki-evaluation:job-7 -->\n### whatever"
	if !HasMarkerForJob(body, "job-7") {
		t.Error("expected body to carry job-7 marker")
	}
	if HasMarkerForJob(body, "job-99") {
		t.Error("unrelated job marker must not match")
	}
	if HasMarkerForJob("no marker at all", "job-7") {
		t.Error("unmarked body must not match")
	}
}

func TestFormat_Golden(t *testing.T) {
	r := processevaluation.Result{
		JobID:    "job-1",
		RepoKeys: []string{"octocat/hello"},
		Tickets: []processevaluation.TicketEvaluation{{
			TicketID: "tk-1", Complexity: ticket.ComplexityStandard, Confidence: 85,
			Summary: "1. Add CRUD endpoints\n2. Wire up the UI",
		}},
	}
	got := Format("Make the thing", r)

	wantSubstrings := []string{
		Marker("job-1"),
		"### Naoki Evaluation — Make the thing",
		"**Complexity:** STANDARD",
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
	if !strings.HasPrefix(got, Marker("job-1")) {
		t.Errorf("marker must be first line; got: %q", strings.SplitN(got, "\n", 2)[0])
	}
}

func TestFormat_RepoKeysSorted(t *testing.T) {
	r := processevaluation.Result{
		JobID:    "job-2",
		RepoKeys: []string{"zz/last", "aa/first"},
		Tickets: []processevaluation.TicketEvaluation{{
			TicketID: "tk-1", Complexity: ticket.ComplexitySimple, Confidence: 90, Summary: "x",
		}},
	}
	got := Format("T", r)
	if strings.Index(got, "aa/first") > strings.Index(got, "zz/last") {
		t.Errorf("repos must be sorted; got: %s", got)
	}
}

func TestFormat_TruncatesOversizedSummary(t *testing.T) {
	huge := strings.Repeat("a", maxSummaryChars+200)
	r := processevaluation.Result{
		JobID: "job-4",
		Tickets: []processevaluation.TicketEvaluation{{
			TicketID: "tk-1", Complexity: ticket.ComplexityStandard, Confidence: 80, Summary: huge,
		}},
	}
	got := Format("T", r)
	if !strings.Contains(got, "…") {
		t.Error("expected truncation ellipsis")
	}
	if len(got) > maxSummaryChars+1024 {
		t.Errorf("output not bounded: %d", len(got))
	}
}

func TestFormat_NoTicketsNotes(t *testing.T) {
	r := processevaluation.Result{JobID: "job-5"}
	got := Format("T", r)
	if !strings.Contains(got, "No ticket evaluation") {
		t.Errorf("empty-tickets should emit explicit notice; got: %s", got)
	}
}
