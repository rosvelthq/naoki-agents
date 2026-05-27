package interfaces

import "context"

// BroadcastService publishes envelopes to realtime channels.
type BroadcastService interface {
	Publish(ctx context.Context, envelopes ...BroadcastEnvelope) error
}

// BroadcastEnvelope is one outbound broadcast. Add variants by implementing
// this interface in the owning use case, not new methods here.
type BroadcastEnvelope interface {
	Channels() []string
	// ID returns empty so the broadcast service generates one (same id across fan-out).
	ID() string
	Kind() string
	Data() []byte
}
