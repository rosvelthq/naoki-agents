package projects

import (
	adddirectives "naokiagents/service/core/application/usecases/projects/directives/add"
	getproject "naokiagents/service/core/application/usecases/projects/get"
	addrepositories "naokiagents/service/core/application/usecases/projects/repositories/add"
)

// --- Request DTOs ---

type CreateProjectRequest struct {
	Name       string `json:"name"`
	BaseBranch string `json:"baseBranch"`
}

type RepoRefDTO struct {
	Ref string `json:"ref"`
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
	Name         string `json:"name"`
	BaseBranch   string `json:"baseBranch"`
	TrackerAlias string `json:"trackerAlias"`
}

type ProjectSummaryDTO struct {
	Name         string `json:"name"`
	Repositories int    `json:"repositories"`
}

type RepoDTOOut struct {
	LocalPath string `json:"localPath"`
	Remote    string `json:"remote"`
}

type DirectiveDTOOut struct {
	Kind    string `json:"kind"`
	Name    string `json:"name"`
	Content string `json:"content"`
}

type GetProjectResponse struct {
	Name         string            `json:"name"`
	BaseBranch   string            `json:"baseBranch"`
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
		repos[i] = RepoDTOOut{LocalPath: rr.LocalPath, Remote: rr.Remote}
	}
	directives := make([]DirectiveDTOOut, len(r.Directives))
	for i, d := range r.Directives {
		directives[i] = DirectiveDTOOut{Kind: string(d.Kind), Name: d.Name, Content: d.Content}
	}
	return GetProjectResponse{
		Name:         r.Name,
		BaseBranch:   r.BaseBranch,
		Repositories: repos,
		Directives:   directives,
	}
}

func toReposResponse(r *addrepositories.Response) RepositoriesResponse {
	items := make([]RepoDTOOut, len(r.Repositories))
	for i, rr := range r.Repositories {
		items[i] = RepoDTOOut{LocalPath: rr.LocalPath, Remote: rr.Remote}
	}
	return RepositoriesResponse{Repositories: items}
}

func toDirectivesResponse(r *adddirectives.Response) DirectivesResponse {
	items := make([]DirectiveDTOOut, len(r.Directives))
	for i, d := range r.Directives {
		items[i] = DirectiveDTOOut{Kind: d.Kind, Name: d.Name, Content: d.Content}
	}
	return DirectivesResponse{Directives: items}
}

