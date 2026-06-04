package organizations

import (
	createorganization "naokiagents/service/core/application/usecases/organizations/create"
	deleteorganization "naokiagents/service/core/application/usecases/organizations/delete"
	getorganization "naokiagents/service/core/application/usecases/organizations/get"
	acceptinvite "naokiagents/service/core/application/usecases/organizations/members/acceptinvite"
	cancelinvite "naokiagents/service/core/application/usecases/organizations/members/cancelinvite"
	previewinvite "naokiagents/service/core/application/usecases/organizations/members/previewinvite"
	inviteorgmember "naokiagents/service/core/application/usecases/organizations/members/invite"
	listinvites "naokiagents/service/core/application/usecases/organizations/members/listinvites"
	listorgmembers "naokiagents/service/core/application/usecases/organizations/members/list"
	removeorgmember "naokiagents/service/core/application/usecases/organizations/members/remove"
	updateorgmember "naokiagents/service/core/application/usecases/organizations/members/update"
	updateorganization "naokiagents/service/core/application/usecases/organizations/update"
)

type Handler struct {
	createOrg    *createorganization.UseCase
	getOrg       *getorganization.UseCase
	updateOrg    *updateorganization.UseCase
	deleteOrg    *deleteorganization.UseCase
	listMembers  *listorgmembers.UseCase
	listInvites   *listinvites.UseCase
	inviteMember  *inviteorgmember.UseCase
	previewInvite *previewinvite.UseCase
	cancelInvite  *cancelinvite.UseCase
	acceptInvite *acceptinvite.UseCase
	updateMember *updateorgmember.UseCase
	removeMember *removeorgmember.UseCase
}

func NewHandler(
	createOrg *createorganization.UseCase,
	getOrg *getorganization.UseCase,
	updateOrg *updateorganization.UseCase,
	deleteOrg *deleteorganization.UseCase,
	listMembers *listorgmembers.UseCase,
	listInvites *listinvites.UseCase,
	inviteMember *inviteorgmember.UseCase,
	previewInvite *previewinvite.UseCase,
	cancelInvite *cancelinvite.UseCase,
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
		listInvites:  listInvites,
		inviteMember: inviteMember,
		previewInvite: previewInvite,
		cancelInvite: cancelInvite,
		acceptInvite: acceptInvite,
		updateMember: updateMember,
		removeMember: removeMember,
	}
}
