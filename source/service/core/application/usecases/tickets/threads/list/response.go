package list

type ThreadItem struct {
	ID   string
	Type string
}

type Response struct {
	Items []ThreadItem
	Total int
}
