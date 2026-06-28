package projects

import getproject "naokiagents/service/core/application/usecases/projects/resources/projects/get"

type CreateProjectRequest struct {
	Name string `json:"name"`
}

type UpdateProjectRequest struct {
	Name string `json:"name"`
}

type UpdateProjectResponse struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// ── Create project from backlog ───────────────────────────────────────────────

type BacklogTaskJSON struct {
	ID              string `json:"id"`
	Title           string `json:"title"`
	Tech            string `json:"tech,omitempty"`
	Priority        string `json:"priority"`
	EstimateTickets int    `json:"estimate_tickets"`
}

type BacklogSectionJSON struct {
	ID       string            `json:"id"`
	Title    string            `json:"title"`
	Icon     string            `json:"icon"`
	Children []BacklogTaskJSON `json:"children"`
}

type StoryItemJSON struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Description string `json:"description"`
}

type StorySectionJSON struct {
	ID       string          `json:"id"`
	Title    string          `json:"title"`
	Children []StoryItemJSON `json:"children"`
}

type RouteItemJSON struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

type RouteSectionJSON struct {
	ID       string          `json:"id"`
	Title    string          `json:"title"`
	Children []RouteItemJSON `json:"children"`
}

type BacklogJSON struct {
	ProductType string               `json:"product_type"`
	Sections    []BacklogSectionJSON `json:"sections"`
	Stories     []StorySectionJSON   `json:"stories"`
	Routes      []RouteSectionJSON   `json:"routes"`
}

type ClarificationJSON struct {
	Question string `json:"question"`
	Answer   string `json:"answer"`
}

type CreateProjectFromBacklogRequest struct {
	Name           string              `json:"name"`
	Description    string              `json:"description"`
	ProductType    string              `json:"product_type"`
	Backlog        BacklogJSON         `json:"backlog"`
	Clarifications []ClarificationJSON `json:"clarifications"`
}

type CreateProjectFromBacklogResponse struct {
	ProjectID      string `json:"project_id"`
	ProjectName    string `json:"project_name"`
	TrackerID      string `json:"tracker_id"`
	TicketID       string `json:"ticket_id"`
	TicketsCreated int    `json:"tickets_created"`
	AgentID        string `json:"agent_id"`
	AgentName      string `json:"agent_name"`
	SkillID        string `json:"skill_id"`
	SkillName      string `json:"skill_name"`
}

type DirectiveRefDTO struct {
	Ref     string `json:"ref"`
	Content string `json:"content"`
}

type AddDirectivesRequest struct {
	Directives []DirectiveRefDTO `json:"directives"`
}

type CreateProjectResponse struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	TrackerAlias string `json:"trackerAlias"`
}

type ProjectSummaryDTO struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Repositories int    `json:"repositories"`
}

type GetProjectResponse struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

func toGetProjectResponse(r *getproject.Response) GetProjectResponse {
	return GetProjectResponse{ID: r.ID, Name: r.Name}
}
