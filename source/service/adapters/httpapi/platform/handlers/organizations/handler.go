package organizations

import (
	createorganization "naokiagents/service/core/application/usecases/organizations/resources/organizations/create"
	deleteorganization "naokiagents/service/core/application/usecases/organizations/resources/organizations/delete"
	getorganization "naokiagents/service/core/application/usecases/organizations/resources/organizations/get"
	acceptinvite "naokiagents/service/core/application/usecases/organizations/capabilities/invites/accept"
	cancelinvite "naokiagents/service/core/application/usecases/organizations/resources/invites/cancel"
	previewinvite "naokiagents/service/core/application/usecases/organizations/resources/invites/preview"
	createinvite "naokiagents/service/core/application/usecases/organizations/resources/invites/create"
	listinvites "naokiagents/service/core/application/usecases/organizations/resources/invites/list"
	listorganizationmembers "naokiagents/service/core/application/usecases/organizations/resources/members/list"
	removeorganizationmember "naokiagents/service/core/application/usecases/organizations/resources/members/remove"
	updateorganizationmember "naokiagents/service/core/application/usecases/organizations/resources/members/update"
	updateorganization "naokiagents/service/core/application/usecases/organizations/resources/organizations/update"
)

type Handler struct {
	createOrg    *createorganization.UseCase
	getOrg       *getorganization.UseCase
	updateOrg    *updateorganization.UseCase
	deleteOrg    *deleteorganization.UseCase
	listMembers  *listorganizationmembers.UseCase
	listInvites   *listinvites.UseCase
	createInvite  *createinvite.UseCase
	previewInvite *previewinvite.UseCase
	cancelInvite  *cancelinvite.UseCase
	acceptInvite *acceptinvite.UseCase
	updateMember *updateorganizationmember.UseCase
	removeMember *removeorganizationmember.UseCase
}

func NewHandler(
	createOrg *createorganization.UseCase,
	getOrg *getorganization.UseCase,
	updateOrg *updateorganization.UseCase,
	deleteOrg *deleteorganization.UseCase,
	listMembers *listorganizationmembers.UseCase,
	listInvites *listinvites.UseCase,
	createInvite *createinvite.UseCase,
	previewInvite *previewinvite.UseCase,
	cancelInvite *cancelinvite.UseCase,
	acceptInvite *acceptinvite.UseCase,
	updateMember *updateorganizationmember.UseCase,
	removeMember *removeorganizationmember.UseCase,
) *Handler {
	return &Handler{
		createOrg:    createOrg,
		getOrg:       getOrg,
		updateOrg:    updateOrg,
		deleteOrg:    deleteOrg,
		listMembers:  listMembers,
		listInvites:  listInvites,
		createInvite: createInvite,
		previewInvite: previewInvite,
		cancelInvite: cancelInvite,
		acceptInvite: acceptInvite,
		updateMember: updateMember,
		removeMember: removeMember,
	}
}
