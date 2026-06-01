package linkrepository

import "naokiagents/service/core/application/interfaces"

type Response struct {
	interfaces.UseCaseBaseResponse
	LinkID         string
	ProjectID      string
	OrganizationID string
	InstallationID string
	RepoID         int64
	RepoFullName   string
}
