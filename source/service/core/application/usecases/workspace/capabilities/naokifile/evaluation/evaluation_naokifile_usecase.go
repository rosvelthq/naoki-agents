package evaluation

import (
	"context"

	"naokiagents/service/core/application/interfaces"
	evaluate "naokiagents/service/core/application/usecases/workspace/capabilities/repository/evaluate"
	"naokiagents/service/core/application/usecases/workspace/capabilities/repository/finalize"
	naokifileagent "naokiagents/service/core/application/usecases/workspace/capabilities/naokifile/run"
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

type UseCase struct {
	evaluate evaluator
	finalize finalizer
	agent    naokifileAgent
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
