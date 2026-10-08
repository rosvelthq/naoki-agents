package broadcast

import (
	"encoding/json"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/broadcastenvelope"
)

// ProjectSetupChanged tells project:{id} that a repository being created from
// a template moved to a new stage; clients refetch the project setup.
type ProjectSetupChanged struct {
	ProjectID string
	SetupID   string
	Stage     string
}

var _ interfaces.BroadcastEnvelope = ProjectSetupChanged{}

func (m ProjectSetupChanged) Channels() []string { return []string{projectChannel(m.ProjectID)} }
func (m ProjectSetupChanged) ID() string         { return "" }
func (m ProjectSetupChanged) Kind() string       { return broadcastenvelope.KindProjectSetupChanged }
func (m ProjectSetupChanged) Data() []byte {
	b, err := json.Marshal(map[string]string{
		"projectId": m.ProjectID,
		"setupId":   m.SetupID,
		"stage":     m.Stage,
	})
	if err != nil {
		return []byte(`{}`)
	}
	return b
}
