package composition

import (
	messageattachmentrepo "naokiagents/service/adapters/repositories/messageattachmentrepository/postgresql"
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/services/messageattachments"
	getagentavatar "naokiagents/service/core/application/usecases/organizations/resources/agents/getavatar"
	removeagentavatar "naokiagents/service/core/application/usecases/organizations/resources/agents/removeavatar"
	setagentavatar "naokiagents/service/core/application/usecases/organizations/resources/agents/setavatar"
	getlogo "naokiagents/service/core/application/usecases/organizations/resources/organizations/getlogo"
	removelogo "naokiagents/service/core/application/usecases/organizations/resources/organizations/removelogo"
	setlogo "naokiagents/service/core/application/usecases/organizations/resources/organizations/setlogo"
	uploadattachment "naokiagents/service/core/application/usecases/tickets/resources/attachments/upload"
	"naokiagents/service/core/ports/input"
	"naokiagents/service/core/ports/output"
	"naokiagents/service/infrastructure/di"
)

// registerStorageUseCases registers the org-scoped image use cases (org logo,
// agent avatar). Account avatars are auth tier and wired as singletons in
// WireInfra. Only called when object storage is enabled.
func registerStorageUseCases(app *App, deps RegisterDeps) {
	AddScoped(app, func(r di.Resolver) (output.MessageAttachmentRepository, error) {
		return messageattachmentrepo.NewRepository(deps.PG, di.MustGet[input.CurrentOrganization](r)), nil
	})
	AddScoped(app, func(r di.Resolver) (interfaces.MessageAttachmentsService, error) {
		return messageattachments.NewService(
			deps.ObjectStorage,
			di.MustGet[output.MessageAttachmentRepository](r),
			di.MustGet[interfaces.LLMCapabilitiesService](r),
			deps.TxMgr,
		), nil
	})
	AddScoped(app, func(r di.Resolver) (*uploadattachment.UseCase, error) {
		return uploadattachment.NewUseCase(
			deps.ObjectStorage,
			deps.BucketRepo,
			di.MustGet[output.TicketRepository](r),
			di.MustGet[input.CurrentOrganization](r),
		), nil
	})

	// output.AgentAvatarPointer is registered in registerCatalogUseCases (always),
	// so the agents list can embed signed URLs whether or not storage is enabled.
	AddScoped(app, func(r di.Resolver) (*setlogo.UseCase, error) {
		return setlogo.NewUseCase(deps.ObjectStorage, deps.BucketRepo, deps.OrgLogoPointer, di.MustGet[input.CurrentOrganization](r)), nil
	})
	AddScoped(app, func(r di.Resolver) (*getlogo.UseCase, error) {
		return getlogo.NewUseCase(deps.ObjectStorage, deps.OrgLogoPointer, di.MustGet[input.CurrentOrganization](r)), nil
	})
	AddScoped(app, func(r di.Resolver) (*removelogo.UseCase, error) {
		return removelogo.NewUseCase(deps.ObjectStorage, deps.OrgLogoPointer, di.MustGet[input.CurrentOrganization](r)), nil
	})

	AddScoped(app, func(r di.Resolver) (*setagentavatar.UseCase, error) {
		return setagentavatar.NewUseCase(deps.ObjectStorage, deps.BucketRepo, di.MustGet[output.OrgAgentRepository](r), di.MustGet[output.AgentAvatarPointer](r), di.MustGet[input.CurrentOrganization](r)), nil
	})
	AddScoped(app, func(r di.Resolver) (*getagentavatar.UseCase, error) {
		return getagentavatar.NewUseCase(deps.ObjectStorage, di.MustGet[output.AgentAvatarPointer](r), di.MustGet[input.CurrentOrganization](r)), nil
	})
	AddScoped(app, func(r di.Resolver) (*removeagentavatar.UseCase, error) {
		return removeagentavatar.NewUseCase(deps.ObjectStorage, di.MustGet[output.AgentAvatarPointer](r), di.MustGet[input.CurrentOrganization](r)), nil
	})
}
