package get

import "naokiagents/service/core/application/interfaces"

type Response struct {
	interfaces.UseCaseBaseResponse
	TicketID string
	Repos    []RepositoryStatus
}

type RepositoryStatus struct {
	RepoKey           string
	BaseBranch        string
	HeadBranch        string
	Behind            int
	Ahead             int
	Conflict          bool
	PullRequestNumber int
}
