package broadcast

import "naokiagents/service/core/application/interfaces"

type testBroadcastEnvelope struct {
	channels []string
	id       string
	kind     string
	data     []byte
}

func (m testBroadcastEnvelope) Channels() []string { return m.channels }
func (m testBroadcastEnvelope) ID() string         { return m.id }
func (m testBroadcastEnvelope) Kind() string       { return m.kind }
func (m testBroadcastEnvelope) Data() []byte       { return m.data }

var _ interfaces.BroadcastEnvelope = testBroadcastEnvelope{}
