package decorators_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"naokiagents/service/core/application/interfaces"
	broadcastdecorators "naokiagents/service/core/application/library/broadcast/decorators"
	"naokiagents/service/core/domain/broadcastenvelope"
	"naokiagents/service/core/domain/job"
)

type stubHandler struct {
	kind       job.Kind
	handle     func(context.Context, job.Job) (interfaces.WorkerHandlerResult, error)
	handleable func(context.Context, job.Job) (interfaces.WorkerReadyResult, error)
}

func (s *stubHandler) Kind() job.Kind { return s.kind }

func (s *stubHandler) IsHandleable(ctx context.Context, j job.Job) (interfaces.WorkerReadyResult, error) {
	if s.handleable != nil {
		return s.handleable(ctx, j)
	}
	return interfaces.WorkerReadyResult{Pass: true}, nil
}

func (s *stubHandler) Handle(ctx context.Context, j job.Job) (interfaces.WorkerHandlerResult, error) {
	if s.handle != nil {
		return s.handle(ctx, j)
	}
	return interfaces.WorkerHandlerResult{Status: job.LogStatusSucceeded}, nil
}

type recordingBroadcast struct {
	envelopes []interfaces.BroadcastEnvelope
}

func (r *recordingBroadcast) Publish(_ context.Context, envelopes ...interfaces.BroadcastEnvelope) error {
	r.envelopes = append(r.envelopes, envelopes...)
	return nil
}

func TestTicketJobBroadcastHandler_HandleErrorPublishesFinished(t *testing.T) {
	broadcast := &recordingBroadcast{}
	inner := &stubHandler{
		kind: job.KindExecution,
		handle: func(context.Context, job.Job) (interfaces.WorkerHandlerResult, error) {
			return interfaces.WorkerHandlerResult{}, errors.New("boom")
		},
	}
	handler := broadcastdecorators.WithTicketJobBroadcast(inner, broadcast)
	j := job.Job{
		ID:      "job-1",
		Kind:    job.KindExecution,
		Payload: []byte(`{"tickets":["ticket-1"]}`),
	}

	_, err := handler.Handle(context.Background(), j)
	if err == nil {
		t.Fatal("expected handle error")
	}

	var finished int
	for _, env := range broadcast.envelopes {
		if env.Kind() != broadcastenvelope.KindTicketJobFinished {
			continue
		}
		finished++
		var data map[string]string
		if err := json.Unmarshal(env.Data(), &data); err != nil {
			t.Fatalf("unmarshal finished: %v", err)
		}
		if data["result"] != string(job.LogStatusFailed) {
			t.Fatalf("result = %q, want FAILED", data["result"])
		}
	}
	if finished != 1 {
		t.Fatalf("finished broadcasts = %d, want 1", finished)
	}
}

func TestTicketJobBroadcastHandler_HandleSuccessPublishesClaimedAndFinished(t *testing.T) {
	broadcast := &recordingBroadcast{}
	inner := &stubHandler{
		kind: job.KindExecution,
		handle: func(context.Context, job.Job) (interfaces.WorkerHandlerResult, error) {
			return interfaces.WorkerHandlerResult{Status: job.LogStatusSucceeded}, nil
		},
	}
	handler := broadcastdecorators.WithTicketJobBroadcast(inner, broadcast)
	j := job.Job{
		ID:      "job-1",
		Kind:    job.KindExecution,
		Payload: []byte(`{"tickets":["ticket-1"]}`),
	}

	if _, err := handler.Handle(context.Background(), j); err != nil {
		t.Fatalf("handle: %v", err)
	}

	var claimed, finished int
	for _, env := range broadcast.envelopes {
		switch env.Kind() {
		case broadcastenvelope.KindTicketJobClaimed:
			claimed++
		case broadcastenvelope.KindTicketJobFinished:
			finished++
			var data map[string]string
			if err := json.Unmarshal(env.Data(), &data); err != nil {
				t.Fatalf("unmarshal finished: %v", err)
			}
			if data["result"] != string(job.LogStatusSucceeded) {
				t.Fatalf("result = %q, want SUCCEEDED", data["result"])
			}
		}
	}
	if claimed != 1 || finished != 1 {
		t.Fatalf("claimed=%d finished=%d, want 1 each", claimed, finished)
	}
}

func TestTicketJobBroadcastHandler_IsHandleableErrorPublishesFinished(t *testing.T) {
	broadcast := &recordingBroadcast{}
	inner := &stubHandler{
		kind: job.KindExecution,
		handleable: func(context.Context, job.Job) (interfaces.WorkerReadyResult, error) {
			return interfaces.WorkerReadyResult{}, errors.New("not ready")
		},
	}
	handler := broadcastdecorators.WithTicketJobBroadcast(inner, broadcast)
	j := job.Job{
		ID:      "job-1",
		Kind:    job.KindExecution,
		Payload: []byte(`{"tickets":["ticket-1"]}`),
	}

	if _, err := handler.IsHandleable(context.Background(), j); err == nil {
		t.Fatal("expected is-handleable error")
	}

	if len(broadcast.envelopes) != 1 {
		t.Fatalf("envelopes = %d, want 1", len(broadcast.envelopes))
	}
	if broadcast.envelopes[0].Kind() != broadcastenvelope.KindTicketJobFinished {
		t.Fatalf("kind = %q, want finished", broadcast.envelopes[0].Kind())
	}
}
