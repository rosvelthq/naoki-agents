package finalize

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"naokiagents/service/core/domain/repoimagebuild"
	"naokiagents/service/core/ports/output"
)

// ErrAwaitingConfiguration marks missing env/secrets; terminal for the job.
var ErrAwaitingConfiguration = errors.New("awaiting_configuration")

// SmokeFailure is a tool-class smoke outcome (not infra).
type SmokeFailure struct {
	Workflow      string
	ExitCode      int
	FailedStep    int
	FailedCommand string
	Message       string
	LogTail       string
}

// ErrSmokeToolFailure is returned when smoke ran but the project did not pass.
// The propose loop maps this to [propose_naokifile.FeedbackSmokeFailed].
type ErrSmokeToolFailure struct {
	Workflow      string
	ExitCode      int
	FailedStep    int
	FailedCommand string
	Message       string
	LogTail       string
}

func (e *ErrSmokeToolFailure) Error() string {
	if e == nil {
		return "smoke failed"
	}
	if strings.TrimSpace(e.Message) != "" {
		return fmt.Sprintf("smoke failed in %s: %s", e.Workflow, strings.TrimSpace(e.Message))
	}
	if e.FailedStep > 0 && e.FailedCommand != "" {
		return fmt.Sprintf("smoke failed in %s: step %d %q exited %d", e.Workflow, e.FailedStep, e.FailedCommand, e.ExitCode)
	}
	return fmt.Sprintf("smoke failed in %s", e.Workflow)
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
			return Response{}, &ErrSmokeToolFailure{
				Workflow: fail.Workflow, ExitCode: fail.ExitCode,
				FailedStep: fail.FailedStep, FailedCommand: fail.FailedCommand,
				Message: fail.Message, LogTail: fail.LogTail,
			}
		}
	}
	suffix := ""
	if cmd.Eval.Cached {
		suffix = " (cached)"
	}
	return Response{Note: fmt.Sprintf("digest %s%s", cmd.Eval.Digest, suffix)}, nil
}
