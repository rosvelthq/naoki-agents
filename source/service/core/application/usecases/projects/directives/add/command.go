package add

import "naokiagents/service/core/domain/project"

type DirectiveRef struct {
	Kind    project.DirectiveKind
	Name    string
	Content string
}

type Command struct {
	OrganizationID string
	ProjectID      string
	Directives     []DirectiveRef
}
