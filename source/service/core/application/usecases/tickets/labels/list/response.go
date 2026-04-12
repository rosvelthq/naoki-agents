package list

type LabelItem struct {
	Label string
}

type Response struct {
	Items []LabelItem
	Total int
}
