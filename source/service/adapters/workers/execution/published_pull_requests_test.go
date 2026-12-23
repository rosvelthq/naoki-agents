package execution

import (
	"testing"

	publishexecution "naokiagents/service/core/application/usecases/tickets/capabilities/ticketsexecution/publish"
)

func TestAppendPublishedPullRequests(t *testing.T) {
	prs := []publishexecution.PublishedPR{{URL: "https://example.com/a/pull/1"}, {URL: "https://example.com/b/pull/2"}}
	if got := appendPublishedPullRequests("publish: boom", nil); got != "publish: boom" {
		t.Fatalf("without pull requests the note changed: %q", got)
	}
	want := "publish: boom; pull requests to check: https://example.com/a/pull/1, https://example.com/b/pull/2"
	if got := appendPublishedPullRequests("publish: boom", prs); got != want {
		t.Fatalf("note = %q, want %q", got, want)
	}
}
