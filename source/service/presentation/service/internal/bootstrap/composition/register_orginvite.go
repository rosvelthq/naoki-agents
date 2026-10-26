package composition

import (
	"naokiagents/service/core/application/interfaces"
	organizationinvitesvc "naokiagents/service/core/application/services/organizationinvite"
	acceptinvite "naokiagents/service/core/application/usecases/organizations/capabilities/invites/accept"
	cancelinvite "naokiagents/service/core/application/usecases/organizations/resources/invites/cancel"
	createinvite "naokiagents/service/core/application/usecases/organizations/resources/invites/create"
	listinvites "naokiagents/service/core/application/usecases/organizations/resources/invites/list"
	previewinvite "naokiagents/service/core/application/usecases/organizations/resources/invites/preview"
	listorganizationmembers "naokiagents/service/core/application/usecases/organizations/resources/members/list"
	removeorganizationmember "naokiagents/service/core/application/usecases/organizations/resources/members/remove"
	updateorganizationmember "naokiagents/service/core/application/usecases/organizations/resources/members/update"
	deleteorganization "naokiagents/service/core/application/usecases/organizations/resources/organizations/delete"
	getorganization "naokiagents/service/core/application/usecases/organizations/resources/organizations/get"
	updateorganization "naokiagents/service/core/application/usecases/organizations/resources/organizations/update"
	"naokiagents/service/core/ports/input"
	"naokiagents/service/core/ports/output"
	"naokiagents/service/infrastructure/di"
)

func registerOrgInviteUseCases(app *App, deps RegisterDeps) {
	AddScoped(app, func(r di.Resolver) (*getorganization.UseCase, error) {
		return getorganization.NewUseCase(
			deps.Platform.Organization,
			deps.OrgLogoPointer,
			imagesOrNoop(deps.ObjectStorage),
			di.MustGet[input.CurrentOrganization](r),
		), nil
	})
	AddScoped(app, func(r di.Resolver) (*updateorganization.UseCase, error) {
		return updateorganization.NewUseCase(deps.Platform.Organization, di.MustGet[input.CurrentOrganization](r)), nil
	})
	AddScoped(app, func(r di.Resolver) (*deleteorganization.UseCase, error) {
		return deleteorganization.NewUseCase(deps.Platform.Organization, di.MustGet[input.CurrentOrganization](r)), nil
	})
	AddScoped(app, func(r di.Resolver) (*listorganizationmembers.UseCase, error) {
		return listorganizationmembers.NewUseCase(
			deps.Platform.Organization,
			deps.Platform.Account,
			deps.AccountAvatarPointer,
			imagesOrNoop(deps.ObjectStorage),
			di.MustGet[input.CurrentOrganization](r),
		), nil
	})
	AddScoped(app, func(r di.Resolver) (*updateorganizationmember.UseCase, error) {
		return updateorganizationmember.NewUseCase(deps.Platform.Organization, di.MustGet[input.CurrentOrganization](r)), nil
	})
	AddScoped(app, func(r di.Resolver) (*listinvites.UseCase, error) {
		return listinvites.NewUseCase(di.MustGet[output.InviteTokenRepository](r)), nil
	})
	AddScoped(app, func(r di.Resolver) (*createinvite.UseCase, error) {
		var inviteDispatch interfaces.JobDispatchService
		if deps.InviteEmailDispatch {
			inviteDispatch = deps.JobDispatch
		}
		return createinvite.NewUseCase(
			deps.Platform.OrgRole,
			di.MustGet[output.InviteTokenRepository](r),
			inviteDispatch,
			deps.TxMgr,
			di.MustGet[input.CurrentOrganization](r),
			di.MustGet[interfaces.EntitlementsService](r),
			deps.OrganizationInvitationCallback,
			deps.SMTPOutboundFrom,
		), nil
	})
	AddScoped(app, func(r di.Resolver) (*previewinvite.UseCase, error) {
		return previewinvite.NewUseCase(
			di.MustGet[organizationinvitesvc.Service](r),
			deps.Platform.Organization,
		), nil
	})
	AddScoped(app, func(r di.Resolver) (*cancelinvite.UseCase, error) {
		return cancelinvite.NewUseCase(di.MustGet[output.InviteTokenRepository](r)), nil
	})
	AddScoped(app, func(r di.Resolver) (*acceptinvite.UseCase, error) {
		return acceptinvite.NewUseCase(
			deps.Platform.Organization,
			di.MustGet[organizationinvitesvc.Service](r),
			di.MustGet[output.InviteTokenRepository](r),
			deps.TxMgr,
			di.MustGet[interfaces.EntitlementsService](r),
			deps.Subscriptions,
		), nil
	})
	AddScoped(app, func(r di.Resolver) (*removeorganizationmember.UseCase, error) {
		return removeorganizationmember.NewUseCase(
			deps.Platform.Organization,
			di.MustGet[output.ProjectMemberRepository](r),
			deps.TxMgr,
			di.MustGet[input.CurrentOrganization](r),
			deps.Subscriptions,
		), nil
	})
}
