package linkrepository

import "naokiagents/service/core/application/interfaces"

type Response struct {
	interfaces.UseCaseBaseResult
	LinkID         string
	ProjectID      string
	OrganizationID string
	InstallationID string
	RepoID         int64
	RepoFullName   string
}
