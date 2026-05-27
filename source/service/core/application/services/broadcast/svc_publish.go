package broadcast

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/broadcastenvelope"
)

func (s *service) Publish(ctx context.Context, envelopes ...interfaces.BroadcastEnvelope) error {
	if s.pub == nil {
		return nil
	}
	for _, in := range envelopes {
		channels := in.Channels()
		if len(channels) == 0 {
			return fmt.Errorf("broadcast: envelope %T has no channels", in)
		}
		for _, ch := range channels {
			if strings.TrimSpace(ch) == "" {
				return fmt.Errorf("broadcast: empty channel")
			}
		}

		id := strings.TrimSpace(in.ID())
		if id == "" {
			id = newBroadcastEnvelopeID()
		}

		data := in.Data()
		if len(bytes.TrimSpace(data)) == 0 || string(data) == "null" {
			data = []byte(`{}`)
		}

		out := broadcastenvelope.Envelope{
			Channels: append([]string(nil), channels...),
			ID:       id,
			Kind:     in.Kind(),
			Data:     json.RawMessage(append(json.RawMessage(nil), data...)),
		}

		for _, channel := range channels {
			if err := s.pub.Publish(ctx, channel, out); err != nil {
				return err
			}
		}
	}
	return nil
}

func newBroadcastEnvelopeID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "00000000000000000000000000000000"
	}
	return hex.EncodeToString(b[:])
}
