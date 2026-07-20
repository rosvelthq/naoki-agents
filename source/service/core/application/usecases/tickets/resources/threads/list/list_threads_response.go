package list

import "naokiagents/service/core/application/interfaces"

type ThreadItem struct {
	ID              string
	Type            string
	Name            string
	AssignedAgentID *string
	MemberIDs       []string
}

type Response struct {
	interfaces.UseCaseBaseResponse
	Items []ThreadItem
	Total int
}
