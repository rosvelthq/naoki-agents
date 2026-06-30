package projectmembers

import "naokiagents/service/core/domain/project"

type AddMemberRequest struct {
	AccountID string `json:"accountId"`
	RoleName  string `json:"roleName,omitempty"`
}

type UpdateMemberRequest struct {
	RoleName string `json:"roleName"`
}

type MemberDTO struct {
	ID             string `json:"id"`
	OrganizationID string `json:"organizationId"`
	ProjectID      string `json:"projectId"`
	AccountID      string `json:"accountId"`
	RoleID         string `json:"roleId"`
}

type ListMembersResponse struct {
	Members []MemberDTO `json:"members"`
}

func toMemberDTO(m project.Member) MemberDTO {
	return MemberDTO{
		ID:        m.ID,
		ProjectID: m.ProjectID,
		AccountID: m.AccountID,
		RoleID:    m.RoleID,
	}
}
