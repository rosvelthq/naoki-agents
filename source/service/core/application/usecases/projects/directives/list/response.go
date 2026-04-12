package list

type DirectiveItem struct {
	Kind    string
	Name    string
	Content string
}

type Response struct {
	Directives []DirectiveItem
	Total      int
}
