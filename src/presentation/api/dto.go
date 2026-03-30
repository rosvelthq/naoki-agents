package main

// CreateProjectRequest is the request body for POST /v1/projects
type CreateProjectRequest struct {
	Name         string               `json:"name"`
	BaseBranch   string               `json:"baseBranch,omitempty"`
	Repositories []RepositoryRefDTO   `json:"repositories,omitempty"`
	Isstrackers  []IsstrackerRefDTO   `json:"isstrackers,omitempty"`
	Directives   []DirectiveRefDTO    `json:"directives,omitempty"`
}

type RepositoryRefDTO struct {
	Ref string `json:"ref"`
}

type IsstrackerRefDTO struct {
	Ref string `json:"ref"`
}

type DirectiveRefDTO struct {
	Ref     string `json:"ref"`
	Content string `json:"content"`
}

// ProjectResponse is the response body for project endpoints
type ProjectResponse struct {
	Name         string              `json:"name"`
	BaseBranch   string              `json:"baseBranch"`
	Repositories []RepositoryDTO     `json:"repositories,omitempty"`
	Isstrackers  []IsstrackerDTO     `json:"isstrackers,omitempty"`
	Directives   []DirectiveDTO      `json:"directives,omitempty"`
}

type RepositoryDTO struct {
	LocalPath string `json:"localPath"`
	Remote    string `json:"remote"`
}

type IsstrackerDTO struct {
	Adapter     string `json:"adapter"`
	DatabaseID  string `json:"databaseId"`
	Enabled     bool   `json:"enabled,omitempty"`
}

type DirectiveDTO struct {
	Kind    string `json:"kind"`
	Name    string `json:"name"`
	Content string `json:"content"`
}

// ProjectListResponse is the response body for GET /v1/projects
type ProjectListResponse struct {
	Projects []ProjectSummaryDTO `json:"projects"`
}

type ProjectSummaryDTO struct {
	Name         string `json:"name"`
	Repositories int    `json:"repositories"`
	Isstrackers  int    `json:"isstrackers"`
}

// ErrorResponse is the standard error response
type ErrorResponse struct {
	Error string `json:"error"`
}

// AddDirectivesRequest is the request body for POST /v1/projects/{name}/directives
type AddDirectivesRequest struct {
	Directives []DirectiveRefDTO `json:"directives"`
}

// DirectivesResponse is the response body for directive endpoints
type DirectivesResponse struct {
	Directives []DirectiveDTO `json:"directives"`
}

// ListDirectivesRequest is the request body for POST /v1/projects/{name}/directives/list
type ListDirectivesRequest struct {
	Kind string `json:"kind,omitempty"`
}

// AddIsstackersRequest is the request body for POST /v1/projects/{name}/isstrackers
type AddIsstackersRequest struct {
	Isstrackers []IsstrackerRefDTO `json:"isstrackers"`
}

// IsstackersResponse is the response body for isstracker endpoints
type IsstackersResponse struct {
	Isstrackers []IsstrackerDTO `json:"isstrackers"`
}

// AddRepositoriesRequest is the request body for POST /v1/projects/{name}/repositories
type AddRepositoriesRequest struct {
	Repositories []RepositoryRefDTO `json:"repositories"`
}

// RepositoriesResponse is the response body for repository endpoints
type RepositoriesResponse struct {
	Repositories []RepositoryDTO `json:"repositories"`
}
