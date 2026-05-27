package broadcast

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"testing"

	"naokiagents/service/core/domain/broadcastenvelope"
)

func TestPublish_ForwardsChannelsAndEnvelope(t *testing.T) {
	pub := &fakePublisher{}
	svc := New(pub)
	_ = svc.Publish(context.Background(), testBroadcastEnvelope{
		channels: []string{"tracker:trk-abc"},
		kind:     broadcastenvelope.KindTicketJobUpdate,
		data:     []byte(`{"jobId":"j-1","jobKind":"TICKETS_EVALUATION","action":"entering_agent_loop"}`),
	})

	if len(pub.calls) != 1 {
		t.Fatalf("calls = %d, want 1", len(pub.calls))
	}
	if pub.calls[0].channel != "tracker:trk-abc" {
		t.Errorf("channel = %q, want tracker:trk-abc", pub.calls[0].channel)
	}
	env := pub.calls[0].envelope
	if env.Kind != broadcastenvelope.KindTicketJobUpdate {
		t.Errorf("Kind = %q", env.Kind)
	}
	if len(env.ID) != 32 || !regexp.MustCompile(`^[0-9a-f]{32}$`).MatchString(env.ID) {
		t.Errorf("ID should be 32 hex chars, got %q", env.ID)
	}
	if len(env.Channels) != 1 || env.Channels[0] != "tracker:trk-abc" {
		t.Errorf("Channels = %#v", env.Channels)
	}
	var data map[string]string
	if err := json.Unmarshal(env.Data, &data); err != nil {
		t.Fatal(err)
	}
	if data["jobId"] != "j-1" {
		t.Errorf("data = %v", data)
	}
}

func TestPublish_UsesProvidedID(t *testing.T) {
	pub := &fakePublisher{}
	svc := New(pub)
	_ = svc.Publish(context.Background(), testBroadcastEnvelope{
		channels: []string{"tracker:trk-1"},
		id:       "custom-broadcast-id",
		kind:     broadcastenvelope.KindTicketJobClaimed,
		data:     []byte(`{}`),
	})
	if pub.calls[0].envelope.ID != "custom-broadcast-id" {
		t.Errorf("ID = %q", pub.calls[0].envelope.ID)
	}
}

func TestPublish_FanOutMultipleChannels(t *testing.T) {
	pub := &fakePublisher{}
	svc := New(pub)
	_ = svc.Publish(context.Background(), testBroadcastEnvelope{
		channels: []string{"tracker:trk-1", "ticket:t-1"},
		kind:     broadcastenvelope.KindTicketJobUpdate,
		data:     []byte(`{"jobId":"j-1","jobKind":"TICKETS_EVALUATION","action":"applying_results"}`),
	})
	if len(pub.calls) != 2 {
		t.Fatalf("calls = %d, want 2", len(pub.calls))
	}
	for i, wantChannel := range []string{"tracker:trk-1", "ticket:t-1"} {
		if pub.calls[i].channel != wantChannel {
			t.Errorf("call[%d].channel = %q", i, pub.calls[i].channel)
		}
		if pub.calls[0].envelope.ID != pub.calls[1].envelope.ID {
			t.Error("same ID expected for fan-out")
		}
	}
}

func TestPublish_PropagatesAdapterError(t *testing.T) {
	pub := &fakePublisher{err: errors.New("realtime down")}
	svc := New(pub)
	err := svc.Publish(context.Background(), testBroadcastEnvelope{
		channels: []string{"tracker:trk-1"},
		kind:     broadcastenvelope.KindTicketJobFinished,
		data:     []byte(`{}`),
	})
	if err == nil {
		t.Fatal("expected error to be propagated")
	}
}

func TestPublish_UnsupportedEnvelope_NoChannels(t *testing.T) {
	svc := New(&fakePublisher{})
	err := svc.Publish(context.Background(), unsupportedEnvelope{})
	if err == nil {
		t.Fatal("expected error for empty channels")
	}
}

type unsupportedEnvelope struct{}

func (unsupportedEnvelope) Channels() []string { return nil }
func (unsupportedEnvelope) ID() string         { return "" }
func (unsupportedEnvelope) Kind() string       { return "X" }
func (unsupportedEnvelope) Data() []byte       { return []byte(`{}`) }
