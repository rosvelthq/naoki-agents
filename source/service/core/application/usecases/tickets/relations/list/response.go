package list

import "naokiagents/service/core/application/interfaces"

type RelationItem struct {
	ID           string
	FromTicketID string
	ToTicketID   string
	Type         string
}

type Response struct {
	interfaces.UseCaseBaseResponse
	Items []RelationItem
	Total int
}
