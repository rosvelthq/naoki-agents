package broadcast

import (
	"context"
	"testing"

	"naokiagents/service/core/domain/broadcastenvelope"
)

type fakePublisher struct {
	calls []call
	err   error
}

type call struct {
	channel  string
	envelope broadcastenvelope.Envelope
}

func (f *fakePublisher) Publish(_ context.Context, channel string, envelope broadcastenvelope.Envelope) error {
	f.calls = append(f.calls, call{channel: channel, envelope: envelope})
	return f.err
}

func TestNew_NilPublisherIsValid(t *testing.T) {
	svc := New(nil)
	if svc == nil {
		t.Fatal("New(nil) must return a non-nil Service")
	}
}

func TestNew_NilPublisher_PublishIsNoop(t *testing.T) {
	svc := New(nil)
	in := testBroadcastEnvelope{
		channels: []string{"tracker:trk-1"},
		kind:     broadcastenvelope.KindTicketJobClaimed,
		data:     []byte(`{"ticket_id":"t-1","job_id":"j-1"}`),
	}
	if err := svc.Publish(context.Background(), in); err != nil {
		t.Errorf("Publish with nil publisher: %v", err)
	}
}
