package list

type Response struct {
	Items []ProjectItem
	Total int
}

type ProjectItem struct {
	Name         string
	Repositories int
}
