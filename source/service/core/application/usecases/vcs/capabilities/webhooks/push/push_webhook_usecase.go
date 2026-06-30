package push

import (
	"context"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	dispatch      Dispatcher
	installations output.VCSInstallationRepository
	repos         output.VCSRepositoryRepository
	linkLookup    output.VCSRepositoryLinkLookup
	jobDispatch   interfaces.JobDispatchService
}

// NewUseCase wires the push handler. dispatch may be nil — Execute then
// validates and logs synchronously (used in legacy and no-webhook-queue modes).
//
// installations / repos / jobDispatch may all be nil — when any one is nil,
// the NAOKIFILE_EVALUATION enqueue path is disabled and pushes flow
// through the dispatcher path only.
//
// linkLookup resolves organization scope for repository-linked jobs.
func NewUseCase(
	dispatch Dispatcher,
	installations output.VCSInstallationRepository,
	repos output.VCSRepositoryRepository,
	linkLookup output.VCSRepositoryLinkLookup,
	jobDispatch interfaces.JobDispatchService,
) *UseCase {
	return &UseCase{
		dispatch:      dispatch,
		installations: installations,
		repos:         repos,
		linkLookup:    linkLookup,
		jobDispatch:   jobDispatch,
	}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)

// Dispatcher receives validated push webhook commands for asynchronous processing.
type Dispatcher interface {
	Dispatch(ctx context.Context, cmd Command) error
}
