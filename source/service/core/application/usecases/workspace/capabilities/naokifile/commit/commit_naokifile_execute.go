package commit

import (
	"context"
	"errors"
	"fmt"

	evaluate "naokiagents/service/core/application/usecases/workspace/capabilities/repository/evaluate"
	finalize "naokiagents/service/core/application/usecases/workspace/capabilities/repository/finalize"
	persist "naokiagents/service/core/application/usecases/workspace/resources/drafts/persist"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if len(cmd.CanonicalYAML) == 0 {
		return Response{}, errors.New("naokifile is empty — write content before calling done")
	}
	parsed, err := u.parser.Parse(ctx, cmd.CanonicalYAML)
	if err != nil {
		return Response{}, fmt.Errorf("%w: %w", ErrParse, err)
	}
	canonical, err := u.parser.Marshal(parsed.Naokifile)
	if err != nil {
		return Response{}, fmt.Errorf("%w: %w", ErrMarshal, err)
	}
	if _, err := u.persist.Execute(ctx, persist.Command{
		RepoID: cmd.RepoID, CanonicalYAML: canonical,
	}); err != nil {
		return Response{}, fmt.Errorf("persist volatile: %w", err)
	}
	// Pin evaluation to the draft just persisted so a bad committed blob
	// cannot override the repair (D-NFL-04 / Lab Slice 0).
	out, err := u.evaluate.Execute(ctx, evaluate.Command{
		RepoID: cmd.RepoID, Log: cmd.Log, PreferDraft: true,
	})
	if err != nil {
		return Response{}, err
	}
	fin, err := u.finalize.Execute(ctx, finalize.Command{
		RepoID: cmd.RepoID, Eval: out, Log: cmd.Log,
	})
	if err != nil {
		return Response{}, err
	}
	return Response{Note: fin.Note}, nil
}
