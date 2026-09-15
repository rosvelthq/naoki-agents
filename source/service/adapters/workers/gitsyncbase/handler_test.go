package gitsyncbase

import (
	"context"
	"testing"

	gitsyncprocess "naokiagents/service/core/application/usecases/tickets/capabilities/gitsync/process"
	"naokiagents/service/core/domain/job"
)

func TestHandler_BadPayload(t *testing.T) {
	t.Parallel()
	h := New(&gitsyncprocess.UseCase{})
	res, err := h.Handle(context.Background(), job.Job{Payload: []byte(`{`)})
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != job.LogStatusUnworkable {
		t.Fatalf("status = %s", res.Status)
	}
}

func TestHandler_MissingTicket(t *testing.T) {
	t.Parallel()
	h := New(&gitsyncprocess.UseCase{})
	res, err := h.Handle(context.Background(), job.Job{Payload: []byte(`{}`)})
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != job.LogStatusUnworkable {
		t.Fatalf("status = %s note=%s", res.Status, res.Note)
	}
}
