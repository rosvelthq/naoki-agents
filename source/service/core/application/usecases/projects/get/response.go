package get

import "naokiagents/service/core/domain/project"

type Response struct {
	Name         string
	BaseBranch   string
	Repositories []RepoItem
	Directives   []DirectiveItem
}

type RepoItem struct {
	LocalPath string
	Remote    string
}

type DirectiveItem struct {
	Kind    project.DirectiveKind
	Name    string
	Content string
}
