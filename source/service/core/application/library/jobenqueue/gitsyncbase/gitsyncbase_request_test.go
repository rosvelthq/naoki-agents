package gitsyncbase_test

import (
	"encoding/json"
	"testing"

	"naokiagents/service/core/application/library/jobenqueue/gitsyncbase"
	"naokiagents/service/core/domain/job"
)

func TestJobRequest_DecodeContract(t *testing.T) {
	t.Parallel()
	req := gitsyncbase.JobRequest{
		TicketID:     "t-1",
		BaseBranch:   "main",
		HeadBranch:   "naoki/exec/t-1/1",
		PublishAfter: true,
	}
	if req.Kind() != job.KindGitSyncBase {
		t.Fatalf("kind = %s", req.Kind())
	}
	raw, err := req.PayloadBytes()
	if err != nil {
		t.Fatal(err)
	}
	p, err := gitsyncbase.Unmarshal(raw)
	if err != nil {
		t.Fatal(err)
	}
	if p.TicketID != "t-1" || p.BaseBranch != "main" || !p.PublishAfter {
		t.Fatalf("payload = %+v", p)
	}
	// Domain payload stays in sync.
	var dom job.GitSyncBasePayload
	if err := json.Unmarshal(raw, &dom); err != nil {
		t.Fatal(err)
	}
	if dom.TicketID != p.TicketID || dom.PublishAfter != p.PublishAfter {
		t.Fatalf("domain mismatch: %+v vs %+v", dom, p)
	}
}

func TestKindValid(t *testing.T) {
	if !job.KindGitSyncBase.IsValid() {
		t.Fatal("GIT_SYNC_BASE must be valid")
	}
	if job.KindGitSyncBase.EnqueuePackageName() != "gitsyncbase" {
		t.Fatalf("enqueue package = %q", job.KindGitSyncBase.EnqueuePackageName())
	}
}

func TestJobRequest_PublishAfterUsesDistinctIdempotencyKey(t *testing.T) {
	manual := gitsyncbase.JobRequest{TicketID: "t-1"}
	publish := gitsyncbase.JobRequest{TicketID: "t-1", PublishAfter: true}

	if got, want := manual.IdempotencyKey(), "git-sync-base:t-1"; got != want {
		t.Fatalf("manual key = %q, want %q", got, want)
	}
	if got, want := publish.IdempotencyKey(), "git-sync-base:t-1:publish"; got != want {
		t.Fatalf("publish key = %q, want %q", got, want)
	}
	if manual.IdempotencyKey() == publish.IdempotencyKey() {
		t.Fatal("manual sync must not absorb publish-after sync")
	}
}
