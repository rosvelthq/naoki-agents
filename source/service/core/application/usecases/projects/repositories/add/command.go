package add

import "naokiagents/service/core/application/interfaces"

type RepoRef struct {
	LocalPath  string
	Remote     string
	BaseBranch string
}

type Command struct {
	interfaces.UseCaseBaseCommand
	OrganizationID string
	ProjectID      string
	Repos          []RepoRef
}
