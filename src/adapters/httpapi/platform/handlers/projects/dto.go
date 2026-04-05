package projects

// --- Ref DTOs (request helpers) ---

// RepositoryRefDTO identifies a repository by local path or remote URL.
type RepositoryRefDTO struct {
	Ref string `json:"ref"`
}

// IsstrackerRefDTO identifies an issue tracker as "adapter@database_id".
type IsstrackerRefDTO struct {
	Ref string `json:"ref"`
}

// DirectiveRefDTO identifies a directive as "kind:name" with optional content.
type DirectiveRefDTO struct {
	Ref     string `json:"ref"`
	Content string `json:"content"`
}

// --- Requests ---

// CreateProjectRequest is the body for POST /v1/projects.
type CreateProjectRequest struct {
	Name         string             `json:"name"`
	BaseBranch   string             `json:"baseBranch,omitempty"`
	Repositories []RepositoryRefDTO `json:"repositories,omitempty"`
	Isstrackers  []IsstrackerRefDTO `json:"isstrackers,omitempty"`
	Directives   []DirectiveRefDTO  `json:"directives,omitempty"`
}

// AddRepositoriesRequest is the body for POST /v1/projects/{name}/repositories.
type AddRepositoriesRequest struct {
	Repositories []RepositoryRefDTO `json:"repositories"`
}

// AddIsstackersRequest is the body for POST /v1/projects/{name}/isstrackers.
type AddIsstackersRequest struct {
	Isstrackers []IsstrackerRefDTO `json:"isstrackers"`
}

// AddDirectivesRequest is the body for POST /v1/projects/{name}/directives.
type AddDirectivesRequest struct {
	Directives []DirectiveRefDTO `json:"directives"`
}

// ListDirectivesRequest is the body for POST /v1/projects/{name}/directives/list.
type ListDirectivesRequest struct {
	Kind string `json:"kind,omitempty"`
}

// --- Responses ---

// ProjectResponse is the full project representation.
type ProjectResponse struct {
	Name         string           `json:"name"`
	BaseBranch   string           `json:"baseBranch"`
	Repositories []RepositoryDTO  `json:"repositories,omitempty"`
	Isstrackers  []IsstrackerDTO  `json:"isstrackers,omitempty"`
	Directives   []DirectiveDTO   `json:"directives,omitempty"`
}

// ProjectListResponse wraps a list of project summaries.
type ProjectListResponse struct {
	Projects []ProjectSummaryDTO `json:"projects"`
}

// ProjectSummaryDTO is the abbreviated form returned in list responses.
type ProjectSummaryDTO struct {
	Name         string `json:"name"`
	Repositories int    `json:"repositories"`
	Isstrackers  int    `json:"isstrackers"`
}

// RepositoryDTO is the response representation of a repository.
type RepositoryDTO struct {
	LocalPath string `json:"localPath"`
	Remote    string `json:"remote"`
}

// IsstrackerDTO is the response representation of an issue tracker.
type IsstrackerDTO struct {
	Adapter    string `json:"adapter"`
	DatabaseID string `json:"databaseId"`
	Enabled    bool   `json:"enabled,omitempty"`
}

// DirectiveDTO is the response representation of a directive.
type DirectiveDTO struct {
	Kind    string `json:"kind"`
	Name    string `json:"name"`
	Content string `json:"content"`
}

// RepositoriesResponse wraps a list of repositories.
type RepositoriesResponse struct {
	Repositories []RepositoryDTO `json:"repositories"`
}

// IsstackersResponse wraps a list of issue trackers.
type IsstackersResponse struct {
	Isstrackers []IsstrackerDTO `json:"isstrackers"`
}

// DirectivesResponse wraps a list of directives.
type DirectivesResponse struct {
	Directives []DirectiveDTO `json:"directives"`
}
