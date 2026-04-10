package remove

import "naokiagents/service/core/domain/project"

type Command struct {
	AccountID   string
	ProjectName string
	Kind        project.DirectiveKind
	Name        string
}
