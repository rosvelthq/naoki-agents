package broadcast

import (
	"encoding/json"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/broadcastenvelope"
)

type ProjectJobClaimed struct {
	ProjectID string
	JobID     string
	JobKind   string
}

var _ interfaces.BroadcastEnvelope = ProjectJobClaimed{}

func (m ProjectJobClaimed) Channels() []string { return []string{projectChannel(m.ProjectID)} }
func (m ProjectJobClaimed) ID() string         { return "" }
func (m ProjectJobClaimed) Kind() string       { return broadcastenvelope.KindProjectJobClaimed }
func (m ProjectJobClaimed) Data() []byte {
	b, err := json.Marshal(map[string]string{
		"projectId": m.ProjectID,
		"jobId":     m.JobID,
		"jobKind":   m.JobKind,
	})
	if err != nil {
		return []byte(`{}`)
	}
	return b
}
