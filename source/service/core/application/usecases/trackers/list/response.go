package list

type TrackerSummary struct {
	ID          string
	Name        string
	Alias       string
	Integration string
}

type Response struct {
	Items []TrackerSummary
	Total int
}
