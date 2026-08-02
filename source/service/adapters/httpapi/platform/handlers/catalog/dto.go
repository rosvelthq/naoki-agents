package catalog

import (
	"strings"
	"time"

	"naokiagents/service/core/domain/organization"
)

type AgentDTO struct {
	ID             string `json:"id"`
	OrganizationID string `json:"organizationId"`
	Name           string `json:"name"`
	Description    string `json:"description"`
	Status         string `json:"status"`
	CreatedAt      string `json:"createdAt"`
	UpdatedAt      string `json:"updatedAt"`
	// AvatarSignedURL is a short-lived signed URL to the agent avatar (D-27).
	// Empty when the agent has no avatar or storage is disabled.
	AvatarSignedURL string `json:"avatarSignedUrl,omitempty"`
}

type AgentDetailDTO struct {
	AgentDTO
	SkillIDs []string `json:"skillIds"`
}

type ListAgentsResponse struct {
	Agents []AgentDTO `json:"agents"`
}

type CreateAgentRequest struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Status      string `json:"status,omitempty"`
}

type UpdateAgentRequest struct {
	Name        *string `json:"name,omitempty"`
	Description *string `json:"description,omitempty"`
	Status      *string `json:"status,omitempty"`
}

type SkillDTO struct {
	ID             string `json:"id"`
	OrganizationID string `json:"organizationId"`
	Name           string `json:"name"`
	Description    string `json:"description"`
	Content        string `json:"content"`
	CreatedAt      string `json:"createdAt"`
	UpdatedAt      string `json:"updatedAt"`
}

type ListSkillsResponse struct {
	Skills []SkillDTO `json:"skills"`
}

// SystemSkillDTO is a built-in skill. It has no id, organization or timestamps:
// it is not a row, and Tools/JobKinds carry the conditions under which agents
// actually receive it.
type SystemSkillDTO struct {
	Slug        string   `json:"slug"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Tools       []string `json:"tools"`
	JobKinds    []string `json:"jobKinds,omitempty"`
	Content     string   `json:"content"`
}

type ListSystemSkillsResponse struct {
	SystemSkills []SystemSkillDTO `json:"systemSkills"`
}

type CreateSkillRequest struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Content     string `json:"content"`
}

type UpdateSkillRequest struct {
	Name        *string `json:"name,omitempty"`
	Description *string `json:"description,omitempty"`
	Content     *string `json:"content,omitempty"`
}

type DirectiveRelDTO struct {
	Agents       []string `json:"agents,omitempty"`
	Projects     []string `json:"projects,omitempty"`
	Repositories []string `json:"repositories,omitempty"`
	Globs        []string `json:"globs,omitempty"`
	JobKinds     []string `json:"jobKinds,omitempty"`
}

type DirectiveDTO struct {
	ID             string          `json:"id"`
	OrganizationID string          `json:"organizationId"`
	Kind           string          `json:"kind"`
	Name           string          `json:"name"`
	Description    string          `json:"description"`
	Content        string          `json:"content"`
	Rel            DirectiveRelDTO `json:"rel"`
	CreatedAt      string          `json:"createdAt"`
	UpdatedAt      string          `json:"updatedAt"`
}

type ListDirectivesResponse struct {
	Directives []DirectiveDTO `json:"directives"`
}

type CreateDirectiveRequest struct {
	Kind        string          `json:"kind"`
	Name        string          `json:"name"`
	Description string          `json:"description,omitempty"`
	Content     string          `json:"content"`
	Rel         DirectiveRelDTO `json:"rel,omitempty"`
}

type UpdateDirectiveRequest struct {
	Kind        *string          `json:"kind,omitempty"`
	Name        *string          `json:"name,omitempty"`
	Description *string          `json:"description,omitempty"`
	Content     *string          `json:"content,omitempty"`
	Rel         *DirectiveRelDTO `json:"rel,omitempty"`
}

func toAgentDTO(a organization.Agent) AgentDTO {
	return AgentDTO{
		ID: a.ID, OrganizationID: a.OrganizationID, Name: a.Name,
		Description: a.Description, Status: string(a.Status),
		CreatedAt: formatTime(a.CreatedAt), UpdatedAt: formatTime(a.UpdatedAt),
	}
}

func toSkillDTO(s organization.Skill) SkillDTO {
	return SkillDTO{
		ID: s.ID, OrganizationID: s.OrganizationID, Name: s.Name,
		Description: s.Description, Content: s.Content,
		CreatedAt: formatTime(s.CreatedAt), UpdatedAt: formatTime(s.UpdatedAt),
	}
}

func toDirectiveDTO(d organization.Directive) DirectiveDTO {
	return DirectiveDTO{
		ID: d.ID, OrganizationID: d.OrganizationID, Kind: string(d.Kind),
		Name: d.Name, Description: d.Description, Content: d.Content,
		Rel:       toDirectiveRelDTO(d.Rel),
		CreatedAt: formatTime(d.CreatedAt), UpdatedAt: formatTime(d.UpdatedAt),
	}
}

func toDirectiveRelDTO(rel organization.DirectiveRel) DirectiveRelDTO {
	return DirectiveRelDTO{
		Agents: rel.Agents, Projects: rel.Projects, Repositories: rel.Repositories,
		Globs: rel.Globs, JobKinds: rel.JobKinds,
	}
}

func relFromDTO(d DirectiveRelDTO) organization.DirectiveRel {
	return organization.DirectiveRel{
		Agents: d.Agents, Projects: d.Projects, Repositories: d.Repositories,
		Globs: d.Globs, JobKinds: d.JobKinds,
	}
}

func parseAgentStatus(s string) organization.AgentStatus {
	return organization.AgentStatus(strings.ToUpper(strings.TrimSpace(s)))
}

func parseDirectiveKind(s string) organization.DirectiveKind {
	return organization.DirectiveKind(strings.ToUpper(strings.TrimSpace(s)))
}

func formatTime(t time.Time) string {
	return t.UTC().Format(time.RFC3339)
}
