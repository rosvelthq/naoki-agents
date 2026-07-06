package ticketeventappend_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	evalpayload "naokiagents/service/core/application/library/ticketeventappend/evaluated"
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/services/tickets/ticketeventappend"
	"naokiagents/service/core/domain/broadcastenvelope"
	"naokiagents/service/core/domain/ticketevent"
)

type testEvaluatedAppend struct {
	TicketID string
	JobID    string
	Payload  evalpayload.Payload
}

func (testEvaluatedAppend) Kind() ticketevent.Kind { return ticketevent.KindEvaluated }

func (r testEvaluatedAppend) RequestTicketID() string { return r.TicketID }

func (r testEvaluatedAppend) RequestJobID() string { return r.JobID }

func (testEvaluatedAppend) RequestStatus() ticketevent.Status { return ticketevent.StatusSucceeded }

func (r testEvaluatedAppend) PayloadBytes() ([]byte, error) {
	return json.Marshal(r.Payload)
}

type fakeEvents struct {
	appends []ticketevent.Event
}

func (f *fakeEvents) Append(_ context.Context, e ticketevent.Event) (string, error) {
	id := "evt-" + e.TicketID + "-" + string(e.Kind)
	f.appends = append(f.appends, e)
	return id, nil
}

func (*fakeEvents) GetByID(context.Context, string) (*ticketevent.Event, error) {
	panic("unused")
}
func (*fakeEvents) LastByKind(context.Context, string, ticketevent.Kind) (*ticketevent.Event, error) {
	panic("unused")
}
func (*fakeEvents) FindExecutedByAttemptID(context.Context, string, string) (*ticketevent.Event, error) {
	panic("unused")
}
func (*fakeEvents) CountByKindSince(context.Context, string, ticketevent.Kind, time.Time) (int, error) {
	panic("unused")
}
func (*fakeEvents) ListByTicket(context.Context, string, int, int) ([]ticketevent.Event, int, error) {
	panic("unused")
}

type recordingBroadcast struct {
	envelopes []interfaces.BroadcastEnvelope
}

func (r *recordingBroadcast) Publish(_ context.Context, envelopes ...interfaces.BroadcastEnvelope) error {
	r.envelopes = append(r.envelopes, envelopes...)
	return nil
}

func TestAppend_Evaluated(t *testing.T) {
	events := &fakeEvents{}
	bcast := &recordingBroadcast{}
	svc := ticketeventappend.NewService(events, bcast)

	ids, err := svc.Append(context.Background(), testEvaluatedAppend{
		TicketID: "t-1",
		JobID:    "job-1",
		Payload: evalpayload.Payload{
			TechnicalMessage: "ctx",
			Verdict:          "MEDIUM_OR_LOWER",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(ids) != 1 || ids[0] != "evt-t-1-EVALUATED" {
		t.Fatalf("ids = %v", ids)
	}
	if len(events.appends) != 1 || events.appends[0].Kind != ticketevent.KindEvaluated {
		t.Fatalf("appends = %+v", events.appends)
	}
	if len(bcast.envelopes) != 1 {
		t.Fatalf("published = %d", len(bcast.envelopes))
	}
	if bcast.envelopes[0].Kind() != broadcastenvelope.KindTicketEventAppended {
		t.Fatalf("kind = %q", bcast.envelopes[0].Kind())
	}
	var wire struct {
		TicketID       string          `json:"ticket_id"`
		AppendRecordID string          `json:"append_record_id"`
		EventKind      string          `json:"event_kind"`
		Status         string          `json:"status"`
		JobID          string          `json:"job_id"`
		CreatedAt      string          `json:"created_at"`
		Payload        json.RawMessage `json:"payload"`
	}
	if err := json.Unmarshal(bcast.envelopes[0].Data(), &wire); err != nil {
		t.Fatal(err)
	}
	if wire.EventKind != "EVALUATED" ||
		wire.TicketID != "t-1" ||
		wire.AppendRecordID != "evt-t-1-EVALUATED" ||
		wire.Status != "SUCCEEDED" ||
		wire.JobID != "job-1" ||
		wire.CreatedAt == "" {
		t.Fatalf("wire = %+v", wire)
	}
	var payload evalpayload.Payload
	if err := json.Unmarshal(wire.Payload, &payload); err != nil {
		t.Fatal(err)
	}
	if payload.Verdict != "MEDIUM_OR_LOWER" {
		t.Fatalf("payload = %+v", payload)
	}
}

func TestAppend_BroadcastFailureDoesNotRollback(t *testing.T) {
	events := &fakeEvents{}
	svc := ticketeventappend.NewService(events, errBroadcast{})

	ids, err := svc.Append(context.Background(), testEvaluatedAppend{
		TicketID: "t-1",
		Payload:  evalpayload.Payload{Verdict: "MEDIUM_OR_LOWER"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(ids) != 1 {
		t.Fatalf("ids = %v", ids)
	}
}

func TestAppend_NilRepo(t *testing.T) {
	svc := ticketeventappend.NewService(nil, nil)
	if _, err := svc.Append(context.Background(), testEvaluatedAppend{TicketID: "t-1"}); err == nil {
		t.Fatal("expected error")
	}
}

type errBroadcast struct{}

func (errBroadcast) Publish(context.Context, ...interfaces.BroadcastEnvelope) error {
	return errors.New("broadcast down")
}
