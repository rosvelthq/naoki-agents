package projects

import (
	adddirectives "naokiagents/service/core/application/usecases/projects/directives/add"
	addisstrackers "naokiagents/service/core/application/usecases/projects/trackers/add"
	addrepositories "naokiagents/service/core/application/usecases/projects/repositories/add"
	getproject "naokiagents/service/core/application/usecases/projects/get"
	listdirectives "naokiagents/service/core/application/usecases/projects/directives/list"
	listisstrackers "naokiagents/service/core/application/usecases/projects/trackers/list"
	listprojects "naokiagents/service/core/application/usecases/projects/list"
	listrepositories "naokiagents/service/core/application/usecases/projects/repositories/list"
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

type TrackerRefDTO struct {
	Ref string `json:"ref"`
}

type AddIssTrackersRequest struct {
	IssTrackers []TrackerRefDTO `json:"isstrackers"`
}

type RemoveIssTrackersRequest struct {
	IssTrackers []TrackerRefDTO `json:"isstrackers"`
}

type DirectiveRefDTO struct {
	Ref     string `json:"ref"`
	Content string `json:"content"`
}

type AddDirectivesRequest struct {
	Directives []DirectiveRefDTO `json:"directives"`
}

type RemoveDirectivesRequest struct {
	Directives []DirectiveRefDTO `json:"directives"`
}

type ListDirectivesRequest struct {
	Kind string `json:"kind"`
}

// --- Response DTOs ---

type CreateProjectResponse struct {
	Name       string `json:"name"`
	BaseBranch string `json:"baseBranch"`
}

type ProjectSummaryDTO struct {
	Name         string `json:"name"`
	Repositories int    `json:"repositories"`
	IssTrackers  int    `json:"isstrackers"`
}

type ListProjectsResponse struct {
	Projects []ProjectSummaryDTO `json:"projects"`
}

type RepoDTOOut struct {
	LocalPath string `json:"localPath"`
	Remote    string `json:"remote"`
}

type TrackerDTOOut struct {
	Adapter     string `json:"adapter"`
	DashboardID string `json:"dashboardId"`
	Enabled     bool   `json:"enabled"`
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
	IssTrackers  []TrackerDTOOut   `json:"isstrackers"`
	Directives   []DirectiveDTOOut `json:"directives"`
}

type RepositoriesResponse struct {
	Repositories []RepoDTOOut `json:"repositories"`
}

type IssTrackersResponse struct {
	IssTrackers []TrackerDTOOut `json:"isstrackers"`
}

type DirectivesResponse struct {
	Directives []DirectiveDTOOut `json:"directives"`
}

// --- Mappers ---

func toListProjectsResponse(r *listprojects.Response) ListProjectsResponse {
	items := make([]ProjectSummaryDTO, len(r.Items))
	for i, it := range r.Items {
		items[i] = ProjectSummaryDTO{
			Name:         it.Name,
			Repositories: it.Repositories,
			IssTrackers:  it.IssTrackers,
		}
	}
	return ListProjectsResponse{Projects: items}
}

func toGetProjectResponse(r *getproject.Response) GetProjectResponse {
	repos := make([]RepoDTOOut, len(r.Repositories))
	for i, rr := range r.Repositories {
		repos[i] = RepoDTOOut{LocalPath: rr.LocalPath, Remote: rr.Remote}
	}
	trackers := make([]TrackerDTOOut, len(r.IssTrackers))
	for i, t := range r.IssTrackers {
		trackers[i] = TrackerDTOOut{Adapter: t.Adapter, DashboardID: t.DashboardID, Enabled: t.Enabled}
	}
	directives := make([]DirectiveDTOOut, len(r.Directives))
	for i, d := range r.Directives {
		directives[i] = DirectiveDTOOut{Kind: string(d.Kind), Name: d.Name, Content: d.Content}
	}
	return GetProjectResponse{
		Name:         r.Name,
		BaseBranch:   r.BaseBranch,
		Repositories: repos,
		IssTrackers:  trackers,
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

func toListReposResponse(r *listrepositories.Response) RepositoriesResponse {
	items := make([]RepoDTOOut, len(r.Repositories))
	for i, rr := range r.Repositories {
		items[i] = RepoDTOOut{LocalPath: rr.LocalPath, Remote: rr.Remote}
	}
	return RepositoriesResponse{Repositories: items}
}

func toTrackersResponse(r *addisstrackers.Response) IssTrackersResponse {
	items := make([]TrackerDTOOut, len(r.IssTrackers))
	for i, t := range r.IssTrackers {
		items[i] = TrackerDTOOut{Adapter: t.Adapter, DashboardID: t.DashboardID, Enabled: t.Enabled}
	}
	return IssTrackersResponse{IssTrackers: items}
}

func toListTrackersResponse(r *listisstrackers.Response) IssTrackersResponse {
	items := make([]TrackerDTOOut, len(r.IssTrackers))
	for i, t := range r.IssTrackers {
		items[i] = TrackerDTOOut{Adapter: t.Adapter, DashboardID: t.DashboardID, Enabled: t.Enabled}
	}
	return IssTrackersResponse{IssTrackers: items}
}

func toDirectivesResponse(r *adddirectives.Response) DirectivesResponse {
	items := make([]DirectiveDTOOut, len(r.Directives))
	for i, d := range r.Directives {
		items[i] = DirectiveDTOOut{Kind: d.Kind, Name: d.Name, Content: d.Content}
	}
	return DirectivesResponse{Directives: items}
}

func toListDirectivesResponse(r *listdirectives.Response) DirectivesResponse {
	items := make([]DirectiveDTOOut, len(r.Directives))
	for i, d := range r.Directives {
		items[i] = DirectiveDTOOut{Kind: d.Kind, Name: d.Name, Content: d.Content}
	}
	return DirectivesResponse{Directives: items}
}
