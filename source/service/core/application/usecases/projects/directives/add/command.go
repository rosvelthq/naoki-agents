package add

import "naokiagents/service/core/domain/project"

type DirectiveRef struct {
	Kind    project.DirectiveKind
	Name    string
	Content string
}

type Command struct {
	AccountID   string
	ProjectName string
	Directives  []DirectiveRef
}
