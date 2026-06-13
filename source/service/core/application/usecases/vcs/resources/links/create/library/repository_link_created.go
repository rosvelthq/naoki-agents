package helpers

import (
	"encoding/json"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/broadcastenvelope"
)

type RepositoryLinkCreated struct {
	ProjectID    string
	RepositoryID string
}

var _ interfaces.BroadcastEnvelope = RepositoryLinkCreated{}

func (m RepositoryLinkCreated) Channels() []string {
	return []string{"project:" + m.ProjectID}
}

func (m RepositoryLinkCreated) ID() string { return "" }

func (m RepositoryLinkCreated) Kind() string { return broadcastenvelope.KindRepositoryLinkCreated }

func (m RepositoryLinkCreated) Data() []byte {
	b, err := json.Marshal(map[string]string{
		"project_id":    m.ProjectID,
		"repository_id": m.RepositoryID,
	})
	if err != nil {
		return []byte(`{}`)
	}
	return b
}
