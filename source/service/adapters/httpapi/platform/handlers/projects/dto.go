package projects

import (
	adddirectives "naokiagents/service/core/application/usecases/projects/directives/add"
	getproject "naokiagents/service/core/application/usecases/projects/get"
)

// --- Request DTOs ---

type CreateProjectRequest struct {
	Name string `json:"name"`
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

// --- Mappers ---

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
