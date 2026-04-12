package list

type RelationItem struct {
	ID           string
	FromTicketID string
	ToTicketID   string
	Type         string
}

type Response struct {
	Items []RelationItem
	Total int
}
