package evaluation

import (
	"context"

	"naokiagents/service/core/application/interfaces"
	naokifileagent "naokiagents/service/core/application/usecases/workspace/capabilities/naokifile/run"
	evaluate "naokiagents/service/core/application/usecases/workspace/capabilities/repository/evaluate"
	"naokiagents/service/core/application/usecases/workspace/capabilities/repository/finalize"
	"naokiagents/service/core/ports/output"
)

type evaluator interface {
	Execute(ctx context.Context, cmd evaluate.Command) (evaluate.Response, error)
}

type finalizer interface {
	Execute(ctx context.Context, cmd finalize.Command) (finalize.Response, error)
}

type naokifileAgent interface {
	Execute(ctx context.Context, cmd naokifileagent.Command) (naokifileagent.Response, error)
}

// repoProfiler starts the repository profile after a successful evaluation.
// StartProfile must return at once: the profile runs on its own and its
// outcome is only logged.
type repoProfiler interface {
	StartProfile(ctx context.Context, cmd naokifileagent.ProfileCommand)
}

type UseCase struct {
	evaluate evaluator
	finalize finalizer
	agent    naokifileAgent
	profiler repoProfiler
	log      output.Logger
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)

func NewUseCase(eval evaluator, finalize finalizer, agent naokifileAgent, log output.Logger) *UseCase {
	return &UseCase{
		evaluate: eval,
		finalize: finalize,
		agent:    agent,
		log:      log,
	}
}

// WithProfiler indexes the repository after each successful evaluation, by
// either path. Without it the evaluation runs as it always did.
func (u *UseCase) WithProfiler(p repoProfiler) *UseCase {
	u.profiler = p
	return u
}

func (u *UseCase) WithLogger(l output.Logger) *UseCase {
	if l != nil {
		u.log = l
	}
	return u
}

func (u *UseCase) svcLog() output.Logger {
	if u.log != nil {
		return u.log
	}
	return output.Discard
}
