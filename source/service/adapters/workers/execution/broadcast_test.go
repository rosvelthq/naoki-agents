package execution

import (
	"context"
	"errors"
	"testing"

	exechelpers "naokiagents/service/core/application/usecases/tickets/execution/helpers"
	"naokiagents/service/core/application/interfaces"
	domainlog "naokiagents/service/core/domain/log"
	"naokiagents/service/core/ports/output"
)

type fakeBroadcast struct {
	envelopes []interfaces.BroadcastEnvelope
	err      error
}

func (f *fakeBroadcast) Publish(_ context.Context, env interfaces.BroadcastEnvelope) error {
	f.envelopes = append(f.envelopes, env)
	return f.err
}

type countLogger struct {
	count int
}

func (c *countLogger) With(func(domainlog.Unknown) domainlog.Unknown) output.Logger { return c }
func (c *countLogger) Log(domainlog.Writable)                                       { c.count++ }

func TestNotifyExecuted_PassesTicketExecutedWithTracker(t *testing.T) {
	svc := &fakeBroadcast{}
	h := New(nil, nil, nil, ticketRepoStub{trackerID: "trk-42"}, svc)
	h.notifyExecuted(context.Background(), "job-99", "tid-abc", output.Discard)

	env, ok := svc.envelopes[0].(exechelpers.TicketExecuted)
	if !ok {
		t.Fatalf("envelope type = %T", svc.envelopes[0])
	}
	if env.Tracker != "trk-42" || env.Ticket != "tid-abc" || env.Job != "job-99" {
		t.Errorf("envelope = %+v", env)
	}
}

func TestNotifyExecuted_ErrorIsLogged(t *testing.T) {
	svc := &fakeBroadcast{err: errors.New("realtime down")}
	h := New(nil, nil, nil, ticketRepoStub{trackerID: "trk-1"}, svc)
	log := &countLogger{}
	h.notifyExecuted(context.Background(), "j-1", "t-1", log)

	if log.count == 0 {
		t.Error("expected error to be logged")
	}
}

func TestNotifyExecuted_LookupErrorSkipsPublish(t *testing.T) {
	svc := &fakeBroadcast{}
	h := New(nil, nil, nil, ticketRepoStub{getErr: errors.New("db down")}, svc)
	log := &countLogger{}
	h.notifyExecuted(context.Background(), "j-1", "t-1", log)

	if len(svc.envelopes) != 0 {
		t.Fatalf("envelopes = %d, want 0", len(svc.envelopes))
	}
	if log.count == 0 {
		t.Error("expected lookup error to be logged")
	}
}

func TestNotifyExecuted_TicketNotFoundSkipsPublish(t *testing.T) {
	svc := &fakeBroadcast{}
	h := New(nil, nil, nil, ticketRepoStub{notFound: true}, svc)
	log := &countLogger{}
	h.notifyExecuted(context.Background(), "j-1", "t-missing", log)

	if len(svc.envelopes) != 0 {
		t.Fatalf("envelopes = %d, want 0", len(svc.envelopes))
	}
	if log.count == 0 {
		t.Error("expected not-found to be logged")
	}
}

func TestNotifyExecuted_EmptyTrackerSkipsPublish(t *testing.T) {
	svc := &fakeBroadcast{}
	h := New(nil, nil, nil, ticketRepoStub{trackerID: ""}, svc)
	log := &countLogger{}
	h.notifyExecuted(context.Background(), "j-1", "t-1", log)

	if len(svc.envelopes) != 0 {
		t.Fatalf("envelopes = %d, want 0", len(svc.envelopes))
	}
	if log.count == 0 {
		t.Error("expected empty tracker to be logged")
	}
}

var _ interfaces.BroadcastService = (*fakeBroadcast)(nil)
