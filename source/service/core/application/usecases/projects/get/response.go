package get

import "naokiagents/service/core/domain/project"

type Response struct {
	Name         string
	BaseBranch   string
	Repositories []RepoItem
	IssTrackers  []TrackerItem
	Directives   []DirectiveItem
}

type RepoItem struct {
	LocalPath string
	Remote    string
}

type TrackerItem struct {
	Adapter     string
	DashboardID string
	Enabled     bool
}

type DirectiveItem struct {
	Kind    project.DirectiveKind
	Name    string
	Content string
}
