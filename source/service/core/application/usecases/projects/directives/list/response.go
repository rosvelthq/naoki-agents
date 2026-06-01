package list

import "naokiagents/service/core/application/interfaces"

type DirectiveItem struct {
	ID      string
	Kind    string
	Name    string
	Content string
}

type Response struct {
	interfaces.UseCaseBaseResponse
	Directives []DirectiveItem
	Total      int
}
