package organizations

import (
	createorganization "naokiagents/service/core/application/usecases/organizations/create"
	deleteorganization "naokiagents/service/core/application/usecases/organizations/delete"
	getorganization "naokiagents/service/core/application/usecases/organizations/get"
	acceptinvite "naokiagents/service/core/application/usecases/organizations/members/accept_invite"
	inviteorgmember "naokiagents/service/core/application/usecases/organizations/members/invite"
	listorgmembers "naokiagents/service/core/application/usecases/organizations/members/list"
	removeorgmember "naokiagents/service/core/application/usecases/organizations/members/remove"
	updateorgmember "naokiagents/service/core/application/usecases/organizations/members/update"
	updateorganization "naokiagents/service/core/application/usecases/organizations/update"
)

type Handler struct {
	createOrg     *createorganization.UseCase
	getOrg        *getorganization.UseCase
	updateOrg     *updateorganization.UseCase
	deleteOrg     *deleteorganization.UseCase
	listMembers   *listorgmembers.UseCase
	inviteMember  *inviteorgmember.UseCase
	acceptInvite  *acceptinvite.UseCase
	updateMember  *updateorgmember.UseCase
	removeMember  *removeorgmember.UseCase
}

func NewHandler(
	createOrg *createorganization.UseCase,
	getOrg *getorganization.UseCase,
	updateOrg *updateorganization.UseCase,
	deleteOrg *deleteorganization.UseCase,
	listMembers *listorgmembers.UseCase,
	inviteMember *inviteorgmember.UseCase,
	acceptInvite *acceptinvite.UseCase,
	updateMember *updateorgmember.UseCase,
	removeMember *removeorgmember.UseCase,
) *Handler {
	return &Handler{
		createOrg:    createOrg,
		getOrg:       getOrg,
		updateOrg:    updateOrg,
		deleteOrg:    deleteOrg,
		listMembers:  listMembers,
		inviteMember: inviteMember,
		acceptInvite: acceptInvite,
		updateMember: updateMember,
		removeMember: removeMember,
	}
}
