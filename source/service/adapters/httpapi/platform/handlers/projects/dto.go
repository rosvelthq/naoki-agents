package projects

import (
	adddirectives "naokiagents/service/core/application/usecases/projects/directives/add"
	getproject "naokiagents/service/core/application/usecases/projects/get"
)

type CreateProjectRequest struct {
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

type CreateProjectFromBacklogRequest struct {
	Name        string      `json:"name"`
	Description string      `json:"description"`
	ProductType string      `json:"product_type"`
	Backlog     BacklogJSON `json:"backlog"`
}

type CreateProjectFromBacklogResponse struct {
	ProjectID      string `json:"project_id"`
	ProjectName    string `json:"project_name"`
	TrackerID      string `json:"tracker_id"`
	TicketsCreated int    `json:"tickets_created"`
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

type DirectiveDTOOut struct {
	ID      string `json:"id"`
	Kind    string `json:"kind"`
	Name    string `json:"name"`
	Content string `json:"content"`
}

type GetProjectResponse struct {
	ID         string            `json:"id"`
	Name       string            `json:"name"`
	Directives []DirectiveDTOOut `json:"directives"`
}

type DirectivesResponse struct {
	Directives []DirectiveDTOOut `json:"directives"`
}

func toGetProjectResponse(r *getproject.Response) GetProjectResponse {
	directives := make([]DirectiveDTOOut, len(r.Directives))
	for i, d := range r.Directives {
		directives[i] = DirectiveDTOOut{ID: d.ID, Kind: string(d.Kind), Name: d.Name, Content: d.Content}
	}
	return GetProjectResponse{
		ID:         r.ID,
		Name:       r.Name,
		Directives: directives,
	}
}

func toDirectivesResponse(r *adddirectives.Response) DirectivesResponse {
	items := make([]DirectiveDTOOut, len(r.Directives))
	for i, d := range r.Directives {
		items[i] = DirectiveDTOOut{ID: d.ID, Kind: d.Kind, Name: d.Name, Content: d.Content}
	}
	return DirectivesResponse{Directives: items}
}
