package broadcast

import (
	"encoding/json"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/broadcastenvelope"
)

type ProjectJobFinished struct {
	ProjectID string
	JobID     string
	JobKind   string
	Result    string
}

var _ interfaces.BroadcastEnvelope = ProjectJobFinished{}

func (m ProjectJobFinished) Channels() []string { return []string{projectChannel(m.ProjectID)} }
func (m ProjectJobFinished) ID() string         { return "" }
func (m ProjectJobFinished) Kind() string       { return broadcastenvelope.KindProjectJobFinished }
func (m ProjectJobFinished) Data() []byte {
	b, err := json.Marshal(map[string]string{
		"projectId": m.ProjectID,
		"jobId":     m.JobID,
		"jobKind":   m.JobKind,
		"result":    m.Result,
	})
	if err != nil {
		return []byte(`{}`)
	}
	return b
}
