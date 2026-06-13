package commit

import (
	"context"

	"naokiagents/service/core/application/interfaces"
	evaluate "naokiagents/service/core/application/usecases/workspace/capabilities/repository/evaluate"
	finalize "naokiagents/service/core/application/usecases/workspace/capabilities/repository/finalize"
	persist "naokiagents/service/core/application/usecases/workspace/resources/drafts/persist"
	"naokiagents/service/core/ports/output"
)

type persister interface {
	Execute(ctx context.Context, cmd persist.Command) (persist.Response, error)
}

type evaluator interface {
	Execute(ctx context.Context, cmd evaluate.Command) (evaluate.Response, error)
}

type finalizer interface {
	Execute(ctx context.Context, cmd finalize.Command) (finalize.Response, error)
}

// UseCase is the agent-loop build step: persist draft → evaluate → record + smoke.
type UseCase struct {
	parser   output.NaokifileParser
	persist  persister
	evaluate evaluator
	finalize finalizer
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)

func NewUseCase(
	parser output.NaokifileParser,
	persist persister,
	evaluate evaluator,
	finalize finalizer,
) *UseCase {
	return &UseCase{parser: parser, persist: persist, evaluate: evaluate, finalize: finalize}
}
