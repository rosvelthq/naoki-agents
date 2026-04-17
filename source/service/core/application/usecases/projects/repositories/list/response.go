package list

import "naokiagents/service/core/application/interfaces"

type RepoItem struct {
	ID         string
	LocalPath  string
	Remote     string
	BaseBranch string
}

type Response struct {
	interfaces.UseCaseBaseResult
	Repositories []RepoItem
	Total        int
}
