package get

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/project"
)

type Response struct {
	interfaces.UseCaseBaseResponse
	ID         string
	Name       string
	Directives []DirectiveItem
}

type DirectiveItem struct {
	ID      string
	Kind    project.DirectiveKind
	Name    string
	Content string
}
