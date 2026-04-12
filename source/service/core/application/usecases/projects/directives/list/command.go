package list

import "naokiagents/service/core/domain/project"

type Command struct {
	OrganizationID string
	ProjectID      string
	Kind           *project.DirectiveKind
	Offset         int
	Limit          int
}
