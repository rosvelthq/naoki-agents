package backlog

// ProductType classifies the kind of product being built.
type ProductType string

const (
	ProductTypeWeb       ProductType = "web"
	ProductTypeMobile    ProductType = "mobile"
	ProductTypeIOS       ProductType = "ios"
	ProductTypeAndroid   ProductType = "android"
	ProductTypeAPI       ProductType = "api"
	ProductTypeFullstack ProductType = "fullstack"
	ProductTypeDesktop   ProductType = "desktop"
)

// Priority classifies how urgent a backlog task is.
type Priority string

const (
	PriorityUrgent Priority = "Urgent"
	PriorityHigh   Priority = "High"
	PriorityMedium Priority = "Medium"
	PriorityLow    Priority = "Low"
)

// BacklogTask is a single development task inside a section.
type BacklogTask struct {
	ID              string
	Title           string
	Tech            string   // e.g. "React · Supabase · Tailwind"
	Priority        Priority
	EstimateTickets int // number of 15-minute work units
}

// BacklogSection groups related BacklogTasks under a named area.
type BacklogSection struct {
	ID       string
	Title    string
	Icon     string
	Children []BacklogTask
}

// StoryItem is a single user story.
type StoryItem struct {
	ID          string
	Title       string
	Description string // "As a [role], I want [goal] so that [benefit]."
}

// StorySection groups related user stories.
type StorySection struct {
	ID       string
	Title    string
	Children []StoryItem
}

// RouteItem is one screen or page in the app.
type RouteItem struct {
	ID    string
	Title string // e.g. "/dashboard/overview" or "Profile Settings"
}

// RouteSection groups related screens (e.g. "Auth", "Dashboard").
type RouteSection struct {
	ID       string
	Title    string
	Children []RouteItem
}

// Backlog is the complete generated output for a product idea.
type Backlog struct {
	ProductType ProductType
	Sections    []BacklogSection
	Stories     []StorySection
	Routes      []RouteSection
}
