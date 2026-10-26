package composition

import (
	"naokiagents/service/core/application/interfaces"
	ticketmove "naokiagents/service/core/application/services/ticketmove"
	provisionsupabasebranch "naokiagents/service/core/application/usecases/projects/capabilities/supabaseticketbranches/provision"
	getboard "naokiagents/service/core/application/usecases/tickets/capabilities/board/get"
	branchstatus "naokiagents/service/core/application/usecases/tickets/capabilities/branchstatus/get"
	gitsyncenqueue "naokiagents/service/core/application/usecases/tickets/capabilities/gitsync/enqueue"
	publishticket "naokiagents/service/core/application/usecases/tickets/capabilities/publishticket"
	setrunmode "naokiagents/service/core/application/usecases/tickets/capabilities/runtimevars/setrunmode"
	setvaluetarget "naokiagents/service/core/application/usecases/tickets/capabilities/runtimevars/setvaluetarget"
	listactionbindings "naokiagents/service/core/application/usecases/tickets/resources/actionbindings/list"
	upsertactionbindings "naokiagents/service/core/application/usecases/tickets/resources/actionbindings/upsert"
	listactionruns "naokiagents/service/core/application/usecases/tickets/resources/actionruns/list"
	createcommentpinmessage "naokiagents/service/core/application/usecases/tickets/resources/commentpinmessages/create"
	createcommentpin "naokiagents/service/core/application/usecases/tickets/resources/commentpins/create"
	deletecommentpin "naokiagents/service/core/application/usecases/tickets/resources/commentpins/delete"
	listcommentpins "naokiagents/service/core/application/usecases/tickets/resources/commentpins/list"
	updatecommentpin "naokiagents/service/core/application/usecases/tickets/resources/commentpins/update"
	listevents "naokiagents/service/core/application/usecases/tickets/resources/events/list"
	addlabel "naokiagents/service/core/application/usecases/tickets/resources/labels/add"
	listlabels "naokiagents/service/core/application/usecases/tickets/resources/labels/list"
	removelabel "naokiagents/service/core/application/usecases/tickets/resources/labels/remove"
	assignmember "naokiagents/service/core/application/usecases/tickets/resources/members/assign"
	listmembers "naokiagents/service/core/application/usecases/tickets/resources/members/list"
	unassignmember "naokiagents/service/core/application/usecases/tickets/resources/members/unassign"
	createmessage "naokiagents/service/core/application/usecases/tickets/resources/messages/create"
	listmessages "naokiagents/service/core/application/usecases/tickets/resources/messages/list"
	addrelation "naokiagents/service/core/application/usecases/tickets/resources/relations/add"
	listrelations "naokiagents/service/core/application/usecases/tickets/resources/relations/list"
	removerelation "naokiagents/service/core/application/usecases/tickets/resources/relations/remove"
	createthread "naokiagents/service/core/application/usecases/tickets/resources/threads/create"
	deletethread "naokiagents/service/core/application/usecases/tickets/resources/threads/delete"
	listthreads "naokiagents/service/core/application/usecases/tickets/resources/threads/list"
	updatethread "naokiagents/service/core/application/usecases/tickets/resources/threads/update"
	createticket "naokiagents/service/core/application/usecases/tickets/resources/tickets/create"
	deleteticket "naokiagents/service/core/application/usecases/tickets/resources/tickets/delete"
	getticket "naokiagents/service/core/application/usecases/tickets/resources/tickets/get"
	listtickets "naokiagents/service/core/application/usecases/tickets/resources/tickets/list"
	updateticket "naokiagents/service/core/application/usecases/tickets/resources/tickets/update"
	deletetracker "naokiagents/service/core/application/usecases/tickets/resources/trackers/delete"
	gettracker "naokiagents/service/core/application/usecases/tickets/resources/trackers/get"
	listtrackers "naokiagents/service/core/application/usecases/tickets/resources/trackers/list"
	overlaysdelete "naokiagents/service/core/application/usecases/tickets/resources/variableoverlays/delete"
	overlayslist "naokiagents/service/core/application/usecases/tickets/resources/variableoverlays/list"
	overlaysupsert "naokiagents/service/core/application/usecases/tickets/resources/variableoverlays/upsert"
	"naokiagents/service/core/ports/output"
	"naokiagents/service/infrastructure/di"
)

func registerTicketUseCases(app *App, deps RegisterDeps) {
	if deps.SupabaseIntegrationService != nil {
		AddScoped(app, func(di.Resolver) (*provisionsupabasebranch.UseCase, error) {
			return provisionsupabasebranch.NewUseCase(deps.SupabaseIntegrationService), nil
		})
	}
	AddScoped(app, func(r di.Resolver) (*listtrackers.UseCase, error) {
		return listtrackers.NewUseCase(
			di.MustGet[output.ProjectRepository](r),
			di.MustGet[output.TicketTrackerRepository](r),
		), nil
	})
	AddScoped(app, func(r di.Resolver) (*listactionruns.UseCase, error) {
		return listactionruns.NewUseCase(
			di.MustGet[output.ProjectRepository](r),
			di.MustGet[output.ActionRunRepository](r),
		), nil
	})
	AddScoped(app, func(r di.Resolver) (*listactionbindings.UseCase, error) {
		return listactionbindings.NewUseCase(
			di.MustGet[output.ProjectRepository](r),
			di.MustGet[output.ActionBindingRepository](r),
		), nil
	})
	AddScoped(app, func(r di.Resolver) (*upsertactionbindings.UseCase, error) {
		return upsertactionbindings.NewUseCase(
			di.MustGet[output.ProjectRepository](r),
			di.MustGet[output.ActionBindingRepository](r),
		), nil
	})
	AddScoped(app, func(r di.Resolver) (*gettracker.UseCase, error) {
		return gettracker.NewUseCase(di.MustGet[output.TicketTrackerRepository](r)), nil
	})
	AddScoped(app, func(r di.Resolver) (*deletetracker.UseCase, error) {
		return deletetracker.NewUseCase(di.MustGet[output.TicketTrackerRepository](r)), nil
	})
	AddScoped(app, func(r di.Resolver) (*createticket.UseCase, error) {
		return createticket.NewUseCase(
			di.MustGet[output.TicketTrackerRepository](r),
			di.MustGet[output.TicketRepository](r),
			di.MustGet[output.TicketMemberRepository](r),
			di.MustGet[output.TicketAgentRepository](r),
			di.MustGet[output.OrgAgentRepository](r),
			deps.Broadcast,
			di.MustGet[interfaces.EntitlementsService](r),
		), nil
	})
	AddScoped(app, func(r di.Resolver) (*getticket.UseCase, error) {
		return getticket.NewUseCase(
			di.MustGet[output.TicketTrackerRepository](r),
			di.MustGet[output.TicketRepository](r),
			di.MustGet[output.TicketMemberRepository](r),
		), nil
	})
	AddScoped(app, func(r di.Resolver) (*listtickets.UseCase, error) {
		return listtickets.NewUseCase(
			di.MustGet[output.TicketTrackerRepository](r),
			di.MustGet[output.TicketRepository](r),
			di.MustGet[output.TicketMemberRepository](r),
		), nil
	})
	AddScoped(app, func(r di.Resolver) (*getboard.UseCase, error) {
		return getboard.NewUseCase(
			di.MustGet[output.ProjectRepository](r),
			di.MustGet[output.TicketTrackerRepository](r),
			di.MustGet[output.TicketRepository](r),
			di.MustGet[output.TicketMemberRepository](r),
			di.MustGet[output.ProjectMemberRepository](r),
			deps.Platform.ProjectRole,
			di.MustGet[output.PermissionEnforcer](r),
			deps.Platform.Thread,
		), nil
	})
	AddScoped(app, func(r di.Resolver) (*deleteticket.UseCase, error) {
		return deleteticket.NewUseCase(
			di.MustGet[output.TicketTrackerRepository](r),
			di.MustGet[output.TicketRepository](r),
			di.MustGet[output.TicketVariableOverlayRepository](r),
			deps.TxMgr,
			deps.Broadcast,
		), nil
	})
	AddScoped(app, func(r di.Resolver) (*addlabel.UseCase, error) {
		return addlabel.NewUseCase(
			di.MustGet[output.TicketTrackerRepository](r),
			di.MustGet[output.TicketRepository](r),
		), nil
	})
	AddScoped(app, func(r di.Resolver) (*removelabel.UseCase, error) {
		return removelabel.NewUseCase(
			di.MustGet[output.TicketTrackerRepository](r),
			di.MustGet[output.TicketRepository](r),
		), nil
	})
	AddScoped(app, func(r di.Resolver) (*listlabels.UseCase, error) {
		return listlabels.NewUseCase(
			di.MustGet[output.TicketTrackerRepository](r),
			di.MustGet[output.TicketRepository](r),
		), nil
	})
	AddScoped(app, func(r di.Resolver) (*addrelation.UseCase, error) {
		return addrelation.NewUseCase(
			di.MustGet[output.TicketTrackerRepository](r),
			di.MustGet[output.TicketRepository](r),
			deps.Broadcast,
		), nil
	})
	AddScoped(app, func(r di.Resolver) (*removerelation.UseCase, error) {
		return removerelation.NewUseCase(
			di.MustGet[output.TicketTrackerRepository](r),
			di.MustGet[output.TicketRepository](r),
			deps.Broadcast,
		), nil
	})
	AddScoped(app, func(r di.Resolver) (*listrelations.UseCase, error) {
		return listrelations.NewUseCase(
			di.MustGet[output.TicketTrackerRepository](r),
			di.MustGet[output.TicketRepository](r),
		), nil
	})
	AddScoped(app, func(r di.Resolver) (*createthread.UseCase, error) {
		return createthread.NewUseCase(
			di.MustGet[output.TicketTrackerRepository](r),
			di.MustGet[output.TicketRepository](r),
			di.MustGet[interfaces.EntitlementsService](r),
		), nil
	})
	AddScoped(app, func(r di.Resolver) (*deletethread.UseCase, error) {
		return deletethread.NewUseCase(
			di.MustGet[output.TicketRepository](r),
		), nil
	})
	AddScoped(app, func(r di.Resolver) (*updatethread.UseCase, error) {
		return updatethread.NewUseCase(
			di.MustGet[output.TicketRepository](r),
		), nil
	})
	AddScoped(app, func(r di.Resolver) (*listthreads.UseCase, error) {
		return listthreads.NewUseCase(
			di.MustGet[output.TicketTrackerRepository](r),
			di.MustGet[output.TicketRepository](r),
		), nil
	})
	AddScoped(app, func(r di.Resolver) (*overlayslist.UseCase, error) {
		return overlayslist.NewUseCase(
			di.MustGet[output.TicketRepository](r),
			di.MustGet[output.TicketVariableOverlayRepository](r),
		), nil
	})
	AddScoped(app, func(r di.Resolver) (*overlaysupsert.UseCase, error) {
		return overlaysupsert.NewUseCase(
			di.MustGet[output.TicketRepository](r),
			di.MustGet[output.TicketTrackerRepository](r),
			di.MustGet[output.VCSRepositoryLinkRepository](r),
			di.MustGet[output.TicketVariableOverlayRepository](r),
		), nil
	})
	AddScoped(app, func(r di.Resolver) (*overlaysdelete.UseCase, error) {
		return overlaysdelete.NewUseCase(
			di.MustGet[output.TicketRepository](r),
			di.MustGet[output.TicketVariableOverlayRepository](r),
		), nil
	})
	AddScoped(app, func(r di.Resolver) (*setvaluetarget.UseCase, error) {
		return setvaluetarget.NewUseCase(di.MustGet[output.TicketRepository](r)), nil
	})
	AddScoped(app, func(r di.Resolver) (*setrunmode.UseCase, error) {
		return setrunmode.NewUseCase(di.MustGet[output.TicketRepository](r)), nil
	})
	AddScoped(app, func(r di.Resolver) (*listevents.UseCase, error) {
		return listevents.NewUseCase(
			di.MustGet[output.TicketTrackerRepository](r),
			di.MustGet[output.TicketRepository](r),
			di.MustGet[output.TicketEventRepository](r),
		), nil
	})
	AddScoped(app, func(r di.Resolver) (*createmessage.UseCase, error) {
		return createmessage.NewUseCase(
			di.MustGet[output.TicketRepository](r),
			deps.Broadcast,
			di.MustGet[interfaces.MessageAttachmentsService](r),
		), nil
	})
	AddScoped(app, func(r di.Resolver) (*listmessages.UseCase, error) {
		return listmessages.NewUseCase(
			di.MustGet[output.TicketRepository](r),
			di.MustGet[interfaces.MessageAttachmentsService](r),
		), nil
	})
	AddScoped(app, func(r di.Resolver) (*createcommentpin.UseCase, error) {
		return createcommentpin.NewUseCase(di.MustGet[output.CommentPinRepository](r), deps.Broadcast), nil
	})
	AddScoped(app, func(r di.Resolver) (*listcommentpins.UseCase, error) {
		return listcommentpins.NewUseCase(di.MustGet[output.CommentPinRepository](r)), nil
	})
	AddScoped(app, func(r di.Resolver) (*updatecommentpin.UseCase, error) {
		return updatecommentpin.NewUseCase(di.MustGet[output.CommentPinRepository](r), deps.Broadcast), nil
	})
	AddScoped(app, func(r di.Resolver) (*deletecommentpin.UseCase, error) {
		return deletecommentpin.NewUseCase(di.MustGet[output.CommentPinRepository](r), deps.Broadcast), nil
	})
	AddScoped(app, func(r di.Resolver) (*createcommentpinmessage.UseCase, error) {
		return createcommentpinmessage.NewUseCase(di.MustGet[output.CommentPinRepository](r), deps.Broadcast), nil
	})
	AddScoped(app, func(r di.Resolver) (*updateticket.UseCase, error) {
		return updateticket.NewUseCase(
			di.MustGet[output.TicketTrackerRepository](r),
			di.MustGet[output.TicketRepository](r),
			di.MustGet[output.TicketAgentRepository](r),
			di.MustGet[output.OrgAgentRepository](r),
			di.MustGet[ticketmove.TicketMoveService](r),
			deps.TxMgr,
			deps.Platform.JobQueue,
		), nil
	})
	AddScoped(app, func(r di.Resolver) (*assignmember.UseCase, error) {
		return assignmember.NewUseCase(
			di.MustGet[output.TicketTrackerRepository](r),
			di.MustGet[output.TicketRepository](r),
			di.MustGet[output.ProjectMemberRepository](r),
			di.MustGet[output.TicketMemberRepository](r),
			deps.Broadcast,
		), nil
	})
	AddScoped(app, func(r di.Resolver) (*unassignmember.UseCase, error) {
		return unassignmember.NewUseCase(
			di.MustGet[output.TicketRepository](r),
			di.MustGet[output.TicketMemberRepository](r),
			deps.Broadcast,
		), nil
	})
	AddScoped(app, func(r di.Resolver) (*listmembers.UseCase, error) {
		return listmembers.NewUseCase(
			di.MustGet[output.TicketRepository](r),
			di.MustGet[output.TicketMemberRepository](r),
		), nil
	})
	AddScoped(app, func(r di.Resolver) (*publishticket.UseCase, error) {
		uc := publishticket.NewUseCase(
			di.MustGet[output.TicketRepository](r),
			di.MustGet[output.TicketEventRepository](r),
			deps.VCSRegistry,
			di.MustGet[ticketmove.TicketMoveService](r),
			di.MustGet[output.TicketTrackerRepository](r),
			di.MustGet[output.VCSRepositoryLinkRepository](r),
			deps.Platform.VCSInstallation,
		)
		if deps.JobDispatch != nil {
			uc = uc.WithActionRuns(
				di.MustGet[output.ActionRunRepository](r),
				di.MustGet[output.ActionBindingRepository](r),
				deps.JobDispatch,
			)
		}
		return uc, nil
	})
	AddScoped(app, func(r di.Resolver) (*branchstatus.UseCase, error) {
		return branchstatus.NewUseCase(
			di.MustGet[output.TicketRepository](r),
			di.MustGet[output.TicketEventRepository](r),
			deps.VCSRegistry,
			di.MustGet[output.TicketTrackerRepository](r),
			di.MustGet[output.VCSRepositoryLinkRepository](r),
			deps.Platform.VCSInstallation,
		), nil
	})
	if deps.JobDispatch != nil {
		AddScoped(app, func(r di.Resolver) (*gitsyncenqueue.UseCase, error) {
			return gitsyncenqueue.NewUseCase(
				di.MustGet[output.TicketRepository](r),
				di.MustGet[output.TicketTrackerRepository](r),
				deps.JobDispatch,
			), nil
		})
	}
}
