package outboundcheck_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	outboundenqueue "naokiagents/service/core/application/library/jobenqueue/outboundcheck"
	currentorganization "naokiagents/service/core/application/services/currentorganization"
	"naokiagents/service/core/application/services/jobdispatch"
	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/domain/outbound"
)

func TestJobRequest_PayloadBytes(t *testing.T) {
	raw, err := outboundenqueue.JobRequest{
		Scope: outbound.Scope{Kind: outbound.ScopeTicket, Value: "tkt-1"},
	}.PayloadBytes()
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	scope, ok := doc["scope"].(map[string]any)
	if !ok {
		t.Fatalf("scope = %v", doc["scope"])
	}
	if scope["kind"] != string(outbound.ScopeTicket) || scope["value"] != "tkt-1" {
		t.Fatalf("scope = %v", scope)
	}
}

func TestJobRequest_IdempotencyAndLock(t *testing.T) {
	r := outboundenqueue.JobRequest{
		Scope: outbound.Scope{Kind: outbound.ScopeTicket, Value: "tkt-1"},
	}
	want := "outbound:TICKET:tkt-1"
	if got := r.IdempotencyKey(); got != want {
		t.Fatalf("idem = %q, want %q", got, want)
	}
	if got := r.LockKey(); got != want {
		t.Fatalf("lock = %q, want %q", got, want)
	}
}

func TestJobRequest_DecodeContract(t *testing.T) {
	raw, err := outboundenqueue.JobRequest{
		Scope: outbound.Scope{Kind: outbound.ScopeTicket, Value: "tkt-1"},
	}.PayloadBytes()
	if err != nil {
		t.Fatal(err)
	}
	p, err := job.UnmarshalOutboundCheckPayload(raw)
	if err != nil {
		t.Fatal(err)
	}
	if p.Scope.Kind != outbound.ScopeTicket || p.Scope.Value != "tkt-1" {
		t.Fatalf("scope = %+v", p.Scope)
	}
}

type fakeQueue struct {
	enqueues []job.Job
}

func (f *fakeQueue) Enqueue(_ context.Context, j job.Job) (job.Job, error) {
	j.ID = "job-" + j.Idempotency
	f.enqueues = append(f.enqueues, j)
	return j, nil
}
func (*fakeQueue) Claim(context.Context, string, []job.Kind) (job.Job, job.JobLog, error) {
	panic("unused")
}
func (*fakeQueue) ClaimCapped(context.Context, string, job.Kind, job.Caps) (job.Job, job.JobLog, error) {
	panic("unused")
}
func (*fakeQueue) Complete(context.Context, job.Lease, job.LogStatus, string, json.RawMessage) error {
	panic("unused")
}
func (*fakeQueue) Fail(context.Context, job.Lease, string, time.Time) error      { panic("unused") }
func (*fakeQueue) Cancel(context.Context, string) error                          { panic("unused") }
func (*fakeQueue) ListByKeys(context.Context, []string, bool) ([]job.Job, error) { return nil, nil }
func (*fakeQueue) GetByID(context.Context, string) (*job.Job, error)             { panic("unused") }
func (*fakeQueue) GetByIDs(context.Context, []string) (map[string]*job.Job, error) {
	return map[string]*job.Job{}, nil
}
func (*fakeQueue) Snooze(context.Context, job.Lease, string, time.Time) error { panic("unused") }
func (*fakeQueue) TouchActivityBatch(context.Context, []string) error         { return nil }

func TestJobRequest_Dispatch(t *testing.T) {
	fq := &fakeQueue{}
	svc := jobdispatch.New(fq, nil)
	ctx := currentorganization.WithContextOrganizationID(context.Background(), "org-1")
	stored, err := svc.Enqueue(ctx, outboundenqueue.JobRequest{
		Scope: outbound.Scope{Kind: outbound.ScopeTicket, Value: "tkt-1"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(stored) != 1 || len(fq.enqueues) != 1 {
		t.Fatalf("stored=%d enqueues=%d", len(stored), len(fq.enqueues))
	}
	got := fq.enqueues[0]
	if got.Kind != job.KindOutboundCheck {
		t.Fatalf("kind = %s", got.Kind)
	}
	wantIDem := "org:org-1:outbound:TICKET:tkt-1"
	if got.Idempotency != wantIDem {
		t.Fatalf("idem = %q", got.Idempotency)
	}
	if got.LockKey != wantIDem {
		t.Fatalf("lock = %q", got.LockKey)
	}
	if got.OrganizationID != "org-1" {
		t.Fatalf("OrganizationID = %q", got.OrganizationID)
	}
}
