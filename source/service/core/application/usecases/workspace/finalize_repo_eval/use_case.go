package finalize_repo_eval

import (
	"context"
	"fmt"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/repoimagebuild"
	"naokiagents/service/core/ports/output"
)

// UseCase upserts a succeeded build row and optionally runs smoke.
type UseCase struct {
	builds output.RepoImageBuildRepository
	smoke  SmokeRunner
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)

func NewUseCase(builds output.RepoImageBuildRepository, smoke SmokeRunner) *UseCase {
	return &UseCase{builds: builds, smoke: smoke}
}

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if cmd.RepoID == "" {
		return Response{}, fmt.Errorf("finalize_repo_eval: empty repository_id")
	}
	build := repoimagebuild.Build{
		RepositoryID: cmd.RepoID,
		Fingerprint:  cmd.Eval.Fingerprint,
		Digest:       string(cmd.Eval.Digest),
		Origin:       cmd.Eval.Origin,
		Status:       repoimagebuild.StatusSucceeded,
	}
	if _, err := u.builds.Upsert(ctx, build); err != nil {
		return Response{}, fmt.Errorf("persist succeeded build: %w: %w", err, output.ErrInfrastructure)
	}
	if u.smoke != nil {
		fail, err := u.smoke.SmokeAfterBuild(ctx, SmokeInput{
			RepositoryID: cmd.RepoID,
			Fingerprint:  cmd.Eval.Fingerprint,
			Digest:       string(cmd.Eval.Digest),
			ImageRef:     cmd.Eval.ImageRef,
			Naokifile:    cmd.Eval.Naokifile,
		})
		if err != nil {
			return Response{}, err
		}
		if fail != nil {
			return Response{}, &ErrSmokeToolFailure{Workflow: fail.Workflow, LogTail: fail.LogTail}
		}
	}
	suffix := ""
	if cmd.Eval.Cached {
		suffix = " (cached)"
	}
	return Response{Note: fmt.Sprintf("digest %s%s", cmd.Eval.Digest, suffix)}, nil
}
