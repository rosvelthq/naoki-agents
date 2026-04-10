package list

type Response struct {
	Items []ProjectItem
}

type ProjectItem struct {
	Name         string
	Repositories int
	IssTrackers  int
}
