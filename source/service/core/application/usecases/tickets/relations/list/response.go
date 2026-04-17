package list

import "naokiagents/service/core/application/interfaces"

type RelationItem struct {
	ID           string
	FromTicketID string
	ToTicketID   string
	Type         string
}

type Response struct {
	interfaces.UseCaseBaseResult
	Items []RelationItem
	Total int
}
