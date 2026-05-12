package projectmembers

import "naokiagents/service/core/domain/project"

type AddMemberRequest struct {
	AccountID string `json:"accountId"`
	RoleID    string `json:"roleId,omitempty"`
}

type UpdateMemberRequest struct {
	RoleID string `json:"roleId"`
}

type MemberDTO struct {
	ID        string `json:"id"`
	ProjectID string `json:"projectId"`
	AccountID string `json:"accountId"`
	RoleID    string `json:"roleId"`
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
