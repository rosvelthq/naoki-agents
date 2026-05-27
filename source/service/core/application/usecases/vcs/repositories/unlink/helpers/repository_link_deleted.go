package helpers

import (
	"encoding/json"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/broadcastenvelope"
)

type RepositoryLinkDeleted struct {
	ProjectID    string
	RepositoryID string
}

var _ interfaces.BroadcastEnvelope = RepositoryLinkDeleted{}

func (m RepositoryLinkDeleted) Channels() []string {
	return []string{"project:" + m.ProjectID}
}

func (m RepositoryLinkDeleted) ID() string { return "" }

func (m RepositoryLinkDeleted) Kind() string { return broadcastenvelope.KindRepositoryLinkDeleted }

func (m RepositoryLinkDeleted) Data() []byte {
	b, err := json.Marshal(map[string]string{
		"project_id":    m.ProjectID,
		"repository_id": m.RepositoryID,
	})
	if err != nil {
		return []byte(`{}`)
	}
	return b
}
