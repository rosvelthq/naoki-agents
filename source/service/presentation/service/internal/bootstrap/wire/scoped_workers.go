package wire

import (
	"context"
	"fmt"
	"strings"

	codereviewworker "naokiagents/service/adapters/workers/codereview"
	decompositionworker "naokiagents/service/adapters/workers/decomposition"
	environmentbootworker "naokiagents/service/adapters/workers/environmentboot"
	environmentteardownworker "naokiagents/service/adapters/workers/environmentteardown"
	evaluationworker "naokiagents/service/adapters/workers/evaluation"
	executionworker "naokiagents/service/adapters/workers/execution"
	gitsyncbaseworker "naokiagents/service/adapters/workers/gitsyncbase"
	naokifileevalworker "naokiagents/service/adapters/workers/naokifileevaluation"
	outboundcheckworker "naokiagents/service/adapters/workers/outboundcheck"
	repoinitworker "naokiagents/service/adapters/workers/repositoryinitialization"
	supabasebranchworker "naokiagents/service/adapters/workers/supabasebranchprovision"
	ticketactionrunworker "naokiagents/service/adapters/workers/ticketactionrun"
	"naokiagents/service/core/application/interfaces"
	currentorganization "naokiagents/service/core/application/services/currentorganization"
	bootenvironment "naokiagents/service/core/application/usecases/orchestrator/capabilities/environments/boot"
	teardownenvironment "naokiagents/service/core/application/usecases/orchestrator/capabilities/environments/teardown"
	outboundcheck "naokiagents/service/core/application/usecases/outbound/check"
	provisionsupabasebranch "naokiagents/service/core/application/usecases/projects/capabilities/supabaseticketbranches/provision"
	applycodereview "naokiagents/service/core/application/usecases/tickets/capabilities/codereview/apply"
	finalizecodereview "naokiagents/service/core/application/usecases/tickets/capabilities/codereview/finalize"
	processcodereview "naokiagents/service/core/application/usecases/tickets/capabilities/codereview/process"
	publishcodereview "naokiagents/service/core/application/usecases/tickets/capabilities/codereview/publish"
	applydecomposition "naokiagents/service/core/application/usecases/tickets/capabilities/decomposition/apply"
	processdecomposition "naokiagents/service/core/application/usecases/tickets/capabilities/decomposition/process"
	gitsyncprocess "naokiagents/service/core/application/usecases/tickets/capabilities/gitsync/process"
	publishticket "naokiagents/service/core/application/usecases/tickets/capabilities/publishticket"
	processticketactions "naokiagents/service/core/application/usecases/tickets/capabilities/ticketactions/process"
	applyevaluation "naokiagents/service/core/application/usecases/tickets/capabilities/ticketsevaluation/apply"
	processevaluation "naokiagents/service/core/application/usecases/tickets/capabilities/ticketsevaluation/process"
	applyexecution "naokiagents/service/core/application/usecases/tickets/capabilities/ticketsexecution/apply"
	processexecution "naokiagents/service/core/application/usecases/tickets/capabilities/ticketsexecution/process"
	publishexecution "naokiagents/service/core/application/usecases/tickets/capabilities/ticketsexecution/publish"
	repoinitprocess "naokiagents/service/core/application/usecases/vcs/capabilities/repositoryinitialization/process"
	naokifileeval "naokiagents/service/core/application/usecases/workspace/capabilities/naokifile/evaluation"
	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/ports/input"
	"naokiagents/service/core/ports/output"
	"naokiagents/service/infrastructure/di"
	"naokiagents/service/presentation/service/internal/bootstrap/composition"
)

func orgScope(app *composition.App, orgID string) (*di.Scope, error) {
	orgID = strings.TrimSpace(orgID)
	if orgID == "" {
		return nil, fmt.Errorf("worker: job organization_id is required")
	}
	s := app.NewScope()
	di.MustGet[input.ScopeContext](s).SetOrganizationID(orgID)
	return s, nil
}

func jobContext(ctx context.Context, scope *di.Scope, orgID string) context.Context {
	return currentorganization.WithContextOrganizationID(di.WithScope(ctx, scope), orgID)
}

type scopedSupabaseBranchWorker struct{ app *composition.App }

func (w *scopedSupabaseBranchWorker) Kind() job.Kind { return job.KindSupabaseBranchProvision }
func (w *scopedSupabaseBranchWorker) handler(scope *di.Scope) *supabasebranchworker.Handler {
	return supabasebranchworker.New(di.MustGet[*provisionsupabasebranch.UseCase](scope))
}
func (w *scopedSupabaseBranchWorker) IsHandleable(ctx context.Context, j job.Job) (interfaces.WorkerReadyResult, error) {
	scope, err := orgScope(w.app, j.OrganizationID)
	if err != nil {
		return interfaces.WorkerReadyResult{}, err
	}
	return w.handler(scope).IsHandleable(jobContext(ctx, scope, j.OrganizationID), j)
}
func (w *scopedSupabaseBranchWorker) Handle(ctx context.Context, j job.Job) (interfaces.WorkerHandlerResult, error) {
	scope, err := orgScope(w.app, j.OrganizationID)
	if err != nil {
		return interfaces.WorkerHandlerResult{}, err
	}
	return w.handler(scope).Handle(jobContext(ctx, scope, j.OrganizationID), j)
}

type scopedEvaluationWorker struct {
	app *composition.App
	log output.Logger
}

func (w *scopedEvaluationWorker) Kind() job.Kind { return job.KindEvaluation }

func (w *scopedEvaluationWorker) evaluationHandler(scope *di.Scope) *evaluationworker.Handler {
	return evaluationworker.New(
		di.MustGet[*processevaluation.UseCase](scope),
		di.MustGet[*applyevaluation.UseCase](scope),
		di.MustGet[interfaces.JobReadinessService](scope),
	).WithLogger(w.log)
}

func (w *scopedEvaluationWorker) IsHandleable(ctx context.Context, j job.Job) (interfaces.WorkerReadyResult, error) {
	scope, err := orgScope(w.app, j.OrganizationID)
	if err != nil {
		return interfaces.WorkerReadyResult{}, err
	}
	return w.evaluationHandler(scope).IsHandleable(jobContext(ctx, scope, j.OrganizationID), j)
}

func (w *scopedEvaluationWorker) Handle(ctx context.Context, j job.Job) (interfaces.WorkerHandlerResult, error) {
	scope, err := orgScope(w.app, j.OrganizationID)
	if err != nil {
		return interfaces.WorkerHandlerResult{}, err
	}
	return w.evaluationHandler(scope).Handle(jobContext(ctx, scope, j.OrganizationID), j)
}

type scopedDecompositionWorker struct {
	app *composition.App
}

func (w *scopedDecompositionWorker) Kind() job.Kind { return job.KindDecomposition }

func (w *scopedDecompositionWorker) decompositionHandler(scope *di.Scope) *decompositionworker.Handler {
	return decompositionworker.New(
		di.MustGet[*processdecomposition.UseCase](scope),
		di.MustGet[*applydecomposition.UseCase](scope),
	)
}

func (w *scopedDecompositionWorker) IsHandleable(ctx context.Context, j job.Job) (interfaces.WorkerReadyResult, error) {
	scope, err := orgScope(w.app, j.OrganizationID)
	if err != nil {
		return interfaces.WorkerReadyResult{}, err
	}
	return w.decompositionHandler(scope).IsHandleable(jobContext(ctx, scope, j.OrganizationID), j)
}

func (w *scopedDecompositionWorker) Handle(ctx context.Context, j job.Job) (interfaces.WorkerHandlerResult, error) {
	scope, err := orgScope(w.app, j.OrganizationID)
	if err != nil {
		return interfaces.WorkerHandlerResult{}, err
	}
	return w.decompositionHandler(scope).Handle(jobContext(ctx, scope, j.OrganizationID), j)
}

type scopedExecutionWorker struct {
	app *composition.App
	log output.Logger
}

func (w *scopedExecutionWorker) Kind() job.Kind { return job.KindExecution }

func (w *scopedExecutionWorker) executionHandler(scope *di.Scope) *executionworker.Handler {
	return executionworker.New(
		di.MustGet[*processexecution.UseCase](scope),
		di.MustGet[*applyexecution.UseCase](scope),
		di.MustGet[*publishexecution.UseCase](scope),
		di.MustGet[interfaces.JobReadinessService](scope),
	).WithLogger(w.log)
}

func (w *scopedExecutionWorker) IsHandleable(ctx context.Context, j job.Job) (interfaces.WorkerReadyResult, error) {
	scope, err := orgScope(w.app, j.OrganizationID)
	if err != nil {
		return interfaces.WorkerReadyResult{}, err
	}
	return w.executionHandler(scope).IsHandleable(jobContext(ctx, scope, j.OrganizationID), j)
}

func (w *scopedExecutionWorker) Handle(ctx context.Context, j job.Job) (interfaces.WorkerHandlerResult, error) {
	scope, err := orgScope(w.app, j.OrganizationID)
	if err != nil {
		return interfaces.WorkerHandlerResult{}, err
	}
	return w.executionHandler(scope).Handle(jobContext(ctx, scope, j.OrganizationID), j)
}

type scopedCodeReviewWorker struct {
	app *composition.App
	log output.Logger
}

func (w *scopedCodeReviewWorker) Kind() job.Kind { return job.KindCodeReview }

func (w *scopedCodeReviewWorker) codeReviewHandler(scope *di.Scope) *codereviewworker.Handler {
	return codereviewworker.New(
		di.MustGet[*processcodereview.UseCase](scope),
		di.MustGet[*applycodereview.UseCase](scope),
		di.MustGet[*publishcodereview.UseCase](scope),
		di.MustGet[*finalizecodereview.UseCase](scope),
	).WithLogger(w.log)
}

func (w *scopedCodeReviewWorker) IsHandleable(ctx context.Context, j job.Job) (interfaces.WorkerReadyResult, error) {
	scope, err := orgScope(w.app, j.OrganizationID)
	if err != nil {
		return interfaces.WorkerReadyResult{}, err
	}
	return w.codeReviewHandler(scope).IsHandleable(jobContext(ctx, scope, j.OrganizationID), j)
}

func (w *scopedCodeReviewWorker) Handle(ctx context.Context, j job.Job) (interfaces.WorkerHandlerResult, error) {
	scope, err := orgScope(w.app, j.OrganizationID)
	if err != nil {
		return interfaces.WorkerHandlerResult{}, err
	}
	return w.codeReviewHandler(scope).Handle(jobContext(ctx, scope, j.OrganizationID), j)
}

type scopedRepoInitWorker struct {
	app       *composition.App
	broadcast interfaces.BroadcastService
}

func (w *scopedRepoInitWorker) Kind() job.Kind { return job.KindRepositoryInitialization }

func (w *scopedRepoInitWorker) repoInitHandler(scope *di.Scope) *repoinitworker.Handler {
	return repoinitworker.New(di.MustGet[*repoinitprocess.UseCase](scope), w.broadcast)
}

func (w *scopedRepoInitWorker) IsHandleable(ctx context.Context, j job.Job) (interfaces.WorkerReadyResult, error) {
	scope, err := orgScope(w.app, j.OrganizationID)
	if err != nil {
		return interfaces.WorkerReadyResult{}, err
	}
	return w.repoInitHandler(scope).IsHandleable(jobContext(ctx, scope, j.OrganizationID), j)
}

func (w *scopedRepoInitWorker) Handle(ctx context.Context, j job.Job) (interfaces.WorkerHandlerResult, error) {
	scope, err := orgScope(w.app, j.OrganizationID)
	if err != nil {
		return interfaces.WorkerHandlerResult{}, err
	}
	return w.repoInitHandler(scope).Handle(jobContext(ctx, scope, j.OrganizationID), j)
}

type scopedNaokifileEvalWorker struct {
	app       *composition.App
	broadcast interfaces.BroadcastService
}

func (w *scopedNaokifileEvalWorker) Kind() job.Kind { return job.KindNaokifileEvaluation }

func (w *scopedNaokifileEvalWorker) naokifileEvalHandler(scope *di.Scope) *naokifileevalworker.Handler {
	return naokifileevalworker.New(
		di.MustGet[*naokifileeval.UseCase](scope),
		di.MustGet[output.NaokifileRepository](scope),
		di.MustGet[output.VCSRepositoryLinkRepository](scope),
		w.broadcast,
	)
}

func (w *scopedNaokifileEvalWorker) IsHandleable(ctx context.Context, j job.Job) (interfaces.WorkerReadyResult, error) {
	scope, err := orgScope(w.app, j.OrganizationID)
	if err != nil {
		return interfaces.WorkerReadyResult{}, err
	}
	return w.naokifileEvalHandler(scope).IsHandleable(jobContext(ctx, scope, j.OrganizationID), j)
}

func (w *scopedNaokifileEvalWorker) Handle(ctx context.Context, j job.Job) (interfaces.WorkerHandlerResult, error) {
	scope, err := orgScope(w.app, j.OrganizationID)
	if err != nil {
		return interfaces.WorkerHandlerResult{}, err
	}
	return w.naokifileEvalHandler(scope).Handle(jobContext(ctx, scope, j.OrganizationID), j)
}

type scopedOutboundCheckWorker struct {
	app *composition.App
}

func (w *scopedOutboundCheckWorker) Kind() job.Kind { return job.KindOutboundCheck }

func (w *scopedOutboundCheckWorker) outboundCheckHandler(scope *di.Scope) *outboundcheckworker.Handler {
	return outboundcheckworker.New(di.MustGet[*outboundcheck.UseCase](scope))
}

func (w *scopedOutboundCheckWorker) IsHandleable(ctx context.Context, j job.Job) (interfaces.WorkerReadyResult, error) {
	scope, err := orgScope(w.app, j.OrganizationID)
	if err != nil {
		return interfaces.WorkerReadyResult{}, err
	}
	return w.outboundCheckHandler(scope).IsHandleable(jobContext(ctx, scope, j.OrganizationID), j)
}

func (w *scopedOutboundCheckWorker) Handle(ctx context.Context, j job.Job) (interfaces.WorkerHandlerResult, error) {
	scope, err := orgScope(w.app, j.OrganizationID)
	if err != nil {
		return interfaces.WorkerHandlerResult{}, err
	}
	return w.outboundCheckHandler(scope).Handle(jobContext(ctx, scope, j.OrganizationID), j)
}

type scopedEnvironmentTeardownWorker struct {
	app *composition.App
}

func (w *scopedEnvironmentTeardownWorker) Kind() job.Kind { return job.KindEnvironmentTeardown }

func (w *scopedEnvironmentTeardownWorker) environmentTeardownHandler(scope *di.Scope) *environmentteardownworker.Handler {
	return environmentteardownworker.New(
		di.MustGet[*teardownenvironment.UseCase](scope),
	)
}

func (w *scopedEnvironmentTeardownWorker) IsHandleable(ctx context.Context, j job.Job) (interfaces.WorkerReadyResult, error) {
	scope, err := orgScope(w.app, j.OrganizationID)
	if err != nil {
		return interfaces.WorkerReadyResult{}, err
	}
	return w.environmentTeardownHandler(scope).IsHandleable(jobContext(ctx, scope, j.OrganizationID), j)
}

func (w *scopedEnvironmentTeardownWorker) Handle(ctx context.Context, j job.Job) (interfaces.WorkerHandlerResult, error) {
	scope, err := orgScope(w.app, j.OrganizationID)
	if err != nil {
		return interfaces.WorkerHandlerResult{}, err
	}
	return w.environmentTeardownHandler(scope).Handle(jobContext(ctx, scope, j.OrganizationID), j)
}

type scopedEnvironmentBootWorker struct {
	app *composition.App
}

func (w *scopedEnvironmentBootWorker) Kind() job.Kind { return job.KindEnvironmentBoot }

func (w *scopedEnvironmentBootWorker) environmentBootHandler(scope *di.Scope) *environmentbootworker.Handler {
	return environmentbootworker.New(di.MustGet[*bootenvironment.UseCase](scope))
}

func (w *scopedEnvironmentBootWorker) IsHandleable(ctx context.Context, j job.Job) (interfaces.WorkerReadyResult, error) {
	scope, err := orgScope(w.app, j.OrganizationID)
	if err != nil {
		return interfaces.WorkerReadyResult{}, err
	}
	return w.environmentBootHandler(scope).IsHandleable(jobContext(ctx, scope, j.OrganizationID), j)
}

func (w *scopedEnvironmentBootWorker) Handle(ctx context.Context, j job.Job) (interfaces.WorkerHandlerResult, error) {
	scope, err := orgScope(w.app, j.OrganizationID)
	if err != nil {
		return interfaces.WorkerHandlerResult{}, err
	}
	return w.environmentBootHandler(scope).Handle(jobContext(ctx, scope, j.OrganizationID), j)
}

type scopedGitSyncBaseWorker struct {
	app *composition.App
}

func (w *scopedGitSyncBaseWorker) Kind() job.Kind { return job.KindGitSyncBase }

func (w *scopedGitSyncBaseWorker) gitSyncBaseHandler(scope *di.Scope) *gitsyncbaseworker.Handler {
	return gitsyncbaseworker.New(di.MustGet[*gitsyncprocess.UseCase](scope)).
		WithPublishAfter(di.MustGet[*publishticket.UseCase](scope))
}

func (w *scopedGitSyncBaseWorker) IsHandleable(ctx context.Context, j job.Job) (interfaces.WorkerReadyResult, error) {
	scope, err := orgScope(w.app, j.OrganizationID)
	if err != nil {
		return interfaces.WorkerReadyResult{}, err
	}
	return w.gitSyncBaseHandler(scope).IsHandleable(jobContext(ctx, scope, j.OrganizationID), j)
}

func (w *scopedGitSyncBaseWorker) Handle(ctx context.Context, j job.Job) (interfaces.WorkerHandlerResult, error) {
	scope, err := orgScope(w.app, j.OrganizationID)
	if err != nil {
		return interfaces.WorkerHandlerResult{}, err
	}
	return w.gitSyncBaseHandler(scope).Handle(jobContext(ctx, scope, j.OrganizationID), j)
}

type scopedTicketActionRunWorker struct {
	app *composition.App
}

func (w *scopedTicketActionRunWorker) Kind() job.Kind { return job.KindTicketActionRun }

func (w *scopedTicketActionRunWorker) ticketActionRunHandler(scope *di.Scope) *ticketactionrunworker.Handler {
	return ticketactionrunworker.New(di.MustGet[*processticketactions.UseCase](scope))
}

func (w *scopedTicketActionRunWorker) IsHandleable(ctx context.Context, j job.Job) (interfaces.WorkerReadyResult, error) {
	scope, err := orgScope(w.app, j.OrganizationID)
	if err != nil {
		return interfaces.WorkerReadyResult{}, err
	}
	return w.ticketActionRunHandler(scope).IsHandleable(jobContext(ctx, scope, j.OrganizationID), j)
}

func (w *scopedTicketActionRunWorker) Handle(ctx context.Context, j job.Job) (interfaces.WorkerHandlerResult, error) {
	scope, err := orgScope(w.app, j.OrganizationID)
	if err != nil {
		return interfaces.WorkerHandlerResult{}, err
	}
	return w.ticketActionRunHandler(scope).Handle(jobContext(ctx, scope, j.OrganizationID), j)
}
