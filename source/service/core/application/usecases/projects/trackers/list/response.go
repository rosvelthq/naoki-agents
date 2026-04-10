package list

type TrackerItem struct {
	Adapter     string
	DashboardID string
	Enabled     bool
}

type Response struct {
	IssTrackers []TrackerItem
}
