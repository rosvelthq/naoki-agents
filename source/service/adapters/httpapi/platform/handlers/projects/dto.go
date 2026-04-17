package projects

import (
	adddirectives "naokiagents/service/core/application/usecases/projects/directives/add"
	getproject "naokiagents/service/core/application/usecases/projects/get"
	addrepositories "naokiagents/service/core/application/usecases/projects/repositories/add"
)

// --- Request DTOs ---

type CreateProjectRequest struct {
	Name string `json:"name"`
}

type RepoRefDTO struct {
	Ref        string `json:"ref"`
	BaseBranch string `json:"baseBranch,omitempty"`
}

type AddRepositoriesRequest struct {
	Repositories []RepoRefDTO `json:"repositories"`
}

type RemoveRepositoriesRequest struct {
	Repositories []RepoRefDTO `json:"repositories"`
}

type DirectiveRefDTO struct {
	Ref     string `json:"ref"`
	Content string `json:"content"`
}

type AddDirectivesRequest struct {
	Directives []DirectiveRefDTO `json:"directives"`
}

// --- Response DTOs ---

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

type RepoDTOOut struct {
	ID         string `json:"id"`
	LocalPath  string `json:"localPath"`
	Remote     string `json:"remote"`
	BaseBranch string `json:"baseBranch"`
}

type DirectiveDTOOut struct {
	ID      string `json:"id"`
	Kind    string `json:"kind"`
	Name    string `json:"name"`
	Content string `json:"content"`
}

type GetProjectResponse struct {
	ID           string            `json:"id"`
	Name         string            `json:"name"`
	Repositories []RepoDTOOut      `json:"repositories"`
	Directives   []DirectiveDTOOut `json:"directives"`
}

type RepositoriesResponse struct {
	Repositories []RepoDTOOut `json:"repositories"`
}

type DirectivesResponse struct {
	Directives []DirectiveDTOOut `json:"directives"`
}

// --- Mappers ---

func toGetProjectResponse(r *getproject.Response) GetProjectResponse {
	repos := make([]RepoDTOOut, len(r.Repositories))
	for i, rr := range r.Repositories {
		repos[i] = RepoDTOOut{ID: rr.ID, LocalPath: rr.LocalPath, Remote: rr.Remote, BaseBranch: rr.BaseBranch}
	}
	directives := make([]DirectiveDTOOut, len(r.Directives))
	for i, d := range r.Directives {
		directives[i] = DirectiveDTOOut{ID: d.ID, Kind: string(d.Kind), Name: d.Name, Content: d.Content}
	}
	return GetProjectResponse{
		ID:           r.ID,
		Name:         r.Name,
		Repositories: repos,
		Directives:   directives,
	}
}

func toReposResponse(r *addrepositories.Response) RepositoriesResponse {
	items := make([]RepoDTOOut, len(r.Repositories))
	for i, rr := range r.Repositories {
		items[i] = RepoDTOOut{ID: rr.ID, LocalPath: rr.LocalPath, Remote: rr.Remote, BaseBranch: rr.BaseBranch}
	}
	return RepositoriesResponse{Repositories: items}
}

func toDirectivesResponse(r *adddirectives.Response) DirectivesResponse {
	items := make([]DirectiveDTOOut, len(r.Directives))
	for i, d := range r.Directives {
		items[i] = DirectiveDTOOut{ID: d.ID, Kind: d.Kind, Name: d.Name, Content: d.Content}
	}
	return DirectivesResponse{Directives: items}
}
