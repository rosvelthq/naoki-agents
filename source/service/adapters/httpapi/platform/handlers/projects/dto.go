package projects

import (
	"time"

	listactivejobs "naokiagents/service/core/application/usecases/projects/capabilities/jobs/listactive"
	getproject "naokiagents/service/core/application/usecases/projects/resources/projects/get"
)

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

type PlannedRepositoryJSON struct {
	Name         string `json:"name"`
	Role         string `json:"role"`
	Description  string `json:"description"`
	ProductType  string `json:"product_type"`
	TemplateHint string `json:"template_hint"`
}

type CreateProjectFromBacklogRequest struct {
	Name           string                  `json:"name"`
	Description    string                  `json:"description"`
	ProductType    string                  `json:"product_type"`
	Backlog        BacklogJSON             `json:"backlog"`
	Clarifications []ClarificationJSON     `json:"clarifications"`
	DesignStyle    string                  `json:"design_style"`
	Repositories   []PlannedRepositoryJSON `json:"repositories"`
}

type CreateProjectFromBacklogResponse struct {
	ProjectID               string                        `json:"project_id"`
	ProjectName             string                        `json:"project_name"`
	TrackerID               string                        `json:"tracker_id"`
	TicketID                string                        `json:"ticket_id"`
	TicketKind              string                        `json:"ticket_kind,omitempty"`
	ChatThreadID            string                        `json:"chat_thread_id,omitempty"`
	TicketsCreated          int                           `json:"tickets_created"`
	AgentID                 string                        `json:"agent_id"`
	AgentName               string                        `json:"agent_name"`
	SkillID                 string                        `json:"skill_id"`
	SkillName               string                        `json:"skill_name"`
	SpecializedSkills       []SkillRef                    `json:"specialized_skills,omitempty"`
	RepositoriesInitialized []RepositoryInitializationRef `json:"repositories_initialized,omitempty"`
}

type SkillRef struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type RepositoryInitializationRef struct {
	Name       string `json:"name"`
	Role       string `json:"role"`
	TemplateID string `json:"template_id"`
	JobID      string `json:"job_id"`
}

type DirectiveRefDTO struct {
	Ref     string `json:"ref"`
	Content string `json:"content"`
}

type AddDirectivesRequest struct {
	Directives []DirectiveRefDTO `json:"directives"`
}

type CreateProjectResponse struct {
	ID             string `json:"id"`
	OrganizationID string `json:"organizationId"`
	Name           string `json:"name"`
	TrackerAlias   string `json:"trackerAlias"`
}

type ProjectSummaryDTO struct {
	ID             string `json:"id"`
	OrganizationID string `json:"organizationId"`
	Name           string `json:"name"`
	Repositories   int    `json:"repositories"`
}

type GetProjectResponse struct {
	ID             string `json:"id"`
	OrganizationID string `json:"organizationId"`
	Name           string `json:"name"`
}

func toGetProjectResponse(orgID string, r *getproject.Response) GetProjectResponse {
	return GetProjectResponse{ID: r.ID, OrganizationID: orgID, Name: r.Name}
}

// ── Active project jobs ───────────────────────────────────────────────────────

type ProjectJobDTO struct {
	JobID     string `json:"job_id"`
	Kind      string `json:"kind"`
	Status    string `json:"status"`
	CreatedAt string `json:"created_at"`
}

type ListActiveJobsResponse struct {
	Jobs []ProjectJobDTO `json:"jobs"`
}

func toListActiveJobsResponse(r *listactivejobs.Response) ListActiveJobsResponse {
	jobs := make([]ProjectJobDTO, 0, len(r.Jobs))
	for _, j := range r.Jobs {
		jobs = append(jobs, ProjectJobDTO{
			JobID:     j.ID,
			Kind:      j.Kind,
			Status:    j.Status,
			CreatedAt: j.CreatedAt.UTC().Format(time.RFC3339),
		})
	}
	return ListActiveJobsResponse{Jobs: jobs}
}
