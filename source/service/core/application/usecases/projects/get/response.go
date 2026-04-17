package get

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/project"
)

type Response struct {
	interfaces.UseCaseBaseResult
	ID           string
	Name         string
	Repositories []RepoItem
	Directives   []DirectiveItem
}

type RepoItem struct {
	ID         string
	LocalPath  string
	Remote     string
	BaseBranch string
}

type DirectiveItem struct {
	ID      string
	Kind    project.DirectiveKind
	Name    string
	Content string
}
