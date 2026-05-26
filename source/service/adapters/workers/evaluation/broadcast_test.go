package evaluation

import (
	"context"
	"errors"
	"testing"

	evalhelpers "naokiagents/service/core/application/usecases/tickets/evaluation/helpers"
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

func TestNotifyEvaluated_NilServiceIsNoop(t *testing.T) {
	h := New(nil, nil, nil, nil, nil, nil, nil, nil)
	h.notifyEvaluated(context.Background(), "j-1", []string{"t-1"}, output.Discard)
}

func TestNotifyEvaluated_PassesTicketEvaluatedWithTracker(t *testing.T) {
	svc := &fakeBroadcast{}
	h := New(nil, nil, nil, ticketRepoStub{trackerID: "trk-99"}, nil, nil, nil, svc)
	h.notifyEvaluated(context.Background(), "job-1", []string{"tid-abc"}, output.Discard)

	env, ok := svc.envelopes[0].(evalhelpers.TicketEvaluated)
	if !ok {
		t.Fatalf("envelope type = %T", svc.envelopes[0])
	}
	if env.Tracker != "trk-99" || env.Ticket != "tid-abc" || env.Job != "job-1" {
		t.Errorf("envelope = %+v", env)
	}
}

func TestNotifyEvaluated_ErrorIsLogged(t *testing.T) {
	svc := &fakeBroadcast{err: errors.New("realtime down")}
	h := New(nil, nil, nil, ticketRepoStub{trackerID: "trk-1"}, nil, nil, nil, svc)
	log := &countLogger{}
	h.notifyEvaluated(context.Background(), "j-1", []string{"t-1"}, log)

	if log.count == 0 {
		t.Error("expected error to be logged")
	}
}

func TestNotifyEvaluated_LookupErrorSkipsPublish(t *testing.T) {
	svc := &fakeBroadcast{}
	h := New(nil, nil, nil, ticketRepoStub{getErr: errors.New("db down")}, nil, nil, nil, svc)
	log := &countLogger{}
	h.notifyEvaluated(context.Background(), "j-1", []string{"t-1"}, log)

	if len(svc.envelopes) != 0 {
		t.Fatalf("envelopes = %d, want 0", len(svc.envelopes))
	}
	if log.count == 0 {
		t.Error("expected lookup error to be logged")
	}
}

func TestNotifyEvaluated_TicketNotFoundSkipsPublish(t *testing.T) {
	svc := &fakeBroadcast{}
	h := New(nil, nil, nil, ticketRepoStub{notFound: true}, nil, nil, nil, svc)
	log := &countLogger{}
	h.notifyEvaluated(context.Background(), "j-1", []string{"t-missing"}, log)

	if len(svc.envelopes) != 0 {
		t.Fatalf("envelopes = %d, want 0", len(svc.envelopes))
	}
	if log.count == 0 {
		t.Error("expected not-found to be logged")
	}
}

func TestNotifyEvaluated_EmptyTrackerSkipsPublish(t *testing.T) {
	svc := &fakeBroadcast{}
	h := New(nil, nil, nil, ticketRepoStub{trackerID: ""}, nil, nil, nil, svc)
	log := &countLogger{}
	h.notifyEvaluated(context.Background(), "j-1", []string{"t-1"}, log)

	if len(svc.envelopes) != 0 {
		t.Fatalf("envelopes = %d, want 0", len(svc.envelopes))
	}
	if log.count == 0 {
		t.Error("expected empty tracker to be logged")
	}
}

var _ interfaces.BroadcastService = (*fakeBroadcast)(nil)
