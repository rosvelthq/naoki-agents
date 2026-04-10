package add

type TrackerRef struct {
	Adapter     string
	DashboardID string
}

type Command struct {
	AccountID   string
	ProjectName string
	Trackers    []TrackerRef
}
