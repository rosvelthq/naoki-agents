package commit_volatile_naokifile

import (
	"context"
	"errors"
	"fmt"

	"naokiagents/service/core/application/interfaces"
	evaluate "naokiagents/service/core/application/usecases/workspace/evaluate_repo"
	"naokiagents/service/core/application/usecases/workspace/finalize_repo_eval"
	persistvirtual "naokiagents/service/core/application/usecases/workspace/persist_virtual_draft"
	"naokiagents/service/core/ports/output"
)

type persister interface {
	Execute(ctx context.Context, cmd persistvirtual.Command) (persistvirtual.Result, error)
}

type evaluator interface {
	Execute(ctx context.Context, cmd evaluate.Command) (evaluate.Response, error)
}

type finalizer interface {
	Execute(ctx context.Context, cmd finalize_repo_eval.Command) (finalize_repo_eval.Response, error)
}

// UseCase is the agent-loop build step: persist draft → evaluate → record + smoke.
type UseCase struct {
	parser    output.NaokifileParser
	persist   persister
	evaluate  evaluator
	finalize  finalizer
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

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if len(cmd.CanonicalYAML) == 0 {
		return Response{}, errors.New("naokifile is empty — write content before calling done")
	}
	parsed, err := u.parser.Parse(ctx, cmd.CanonicalYAML)
	if err != nil {
		return Response{}, fmt.Errorf("parse error: %w", err)
	}
	canonical, err := u.parser.Marshal(parsed.Naokifile)
	if err != nil {
		return Response{}, fmt.Errorf("marshal error: %w", err)
	}
	if _, err := u.persist.Execute(ctx, persistvirtual.Command{
		RepoID: cmd.RepoID, CanonicalYAML: canonical,
	}); err != nil {
		return Response{}, fmt.Errorf("persist volatile: %w", err)
	}
	out, err := u.evaluate.Execute(ctx, evaluate.Command{RepoID: cmd.RepoID, Log: cmd.Log})
	if err != nil {
		return Response{}, err
	}
	fin, err := u.finalize.Execute(ctx, finalize_repo_eval.Command{
		RepoID: cmd.RepoID, Eval: out, Log: cmd.Log,
	})
	if err != nil {
		return Response{}, err
	}
	return Response{Note: fin.Note}, nil
}
