package organizations

import (
	"naokiagents/service/core/domain/organization"
)

type CreateOrganizationRequest struct {
	Name      string `json:"name"`
	Namespace string `json:"namespace,omitempty"`
}

type UpdateOrganizationRequest struct {
	Name string `json:"name"`
}

type OrganizationDTO struct {
	ID               string `json:"id"`
	Name             string `json:"name"`
	Namespace        string `json:"namespace"`
	CreatorAccountID string `json:"creatorAccountId"`
	// LogoSignedURL is a short-lived signed URL to the org logo (D-27). Empty
	// when no logo is set or storage is disabled. Only populated on org detail.
	LogoSignedURL string `json:"logoSignedUrl,omitempty"`
}

type OrganizationWithWarningDTO struct {
	Organization OrganizationDTO `json:"organization"`
	Warning      string          `json:"warning,omitempty"`
}

type ListOrganizationsResponse struct {
	Organizations []OrganizationDTO `json:"organizations"`
}

type MemberDTO struct {
	ID                  string `json:"id"`
	AccountID           string `json:"accountId"`
	OrganizationID      string `json:"organizationId"`
	IsOrganizationOwner bool   `json:"isOrganizationOwner"`
	RoleID              string `json:"roleId,omitempty"`
	Status              string `json:"status"`
	Email               string `json:"email"`
	// AvatarSignedURL is a short-lived signed URL to the member's account avatar
	// (D-27). Empty when the member has no avatar or storage is disabled.
	AvatarSignedURL string `json:"avatarSignedUrl,omitempty"`
}

type ListMembersResponse struct {
	Members []MemberDTO `json:"members"`
}

type InviteMemberRequest struct {
	Email    string `json:"email"`
	RoleName string `json:"roleName,omitempty"`
}

type InviteMemberResponse struct {
	InviteToken string `json:"inviteToken"`
	InviteURL   string `json:"inviteUrl"`
}

type InvitePreviewResponse struct {
	OrganizationName string `json:"organizationName"`
	Email            string `json:"email,omitempty"`
	ExpiresAt        string `json:"expiresAt,omitempty"`
}

type InvitationDTO struct {
	ID        string `json:"id"`
	Email     string `json:"email"`
	RoleID    string `json:"roleId,omitempty"`
	InvitedAt string `json:"invitedAt"`
	ExpiresAt string `json:"expiresAt,omitempty"`
}

type ListInvitationsResponse struct {
	Invitations []InvitationDTO `json:"invitations"`
}

type UpdateMemberRequest struct {
	IsOrganizationOwner *bool   `json:"isOrganizationOwner,omitempty"`
	RoleID              *string `json:"roleId,omitempty"`
}

func toOrganizationDTO(o organization.Organization) OrganizationDTO {
	return OrganizationDTO{
		ID:               o.ID,
		Name:             o.Name,
		Namespace:        o.Namespace,
		CreatorAccountID: o.CreatorAccountID,
	}
}

func toMemberDTO(m organization.Member) MemberDTO {
	dto := MemberDTO{
		ID:                  m.ID,
		AccountID:           m.AccountID,
		OrganizationID:      m.OrganizationID,
		IsOrganizationOwner: m.IsOrganizationOwner,
		Status:              m.Status,
		Email:               m.Email,
	}
	if m.RoleID != nil {
		dto.RoleID = *m.RoleID
	}
	return dto
}
