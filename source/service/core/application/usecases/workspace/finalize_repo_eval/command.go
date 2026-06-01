package finalize_repo_eval

import (
	"context"

	"naokiagents/service/core/application/interfaces"
	evaluate "naokiagents/service/core/application/usecases/workspace/evaluate_repo"
	"naokiagents/service/core/domain/naokifile"
	"naokiagents/service/core/ports/output"
)

// SmokeInput is the post-build smoke contract for [SmokeRunner].
type SmokeInput struct {
	RepositoryID string
	Fingerprint  string
	Digest       string
	ImageRef     string
	Naokifile    naokifile.Naokifile
}

// SmokeRunner runs project-level smoke after a succeeded build row exists.
type SmokeRunner interface {
	SmokeAfterBuild(ctx context.Context, in SmokeInput) (*SmokeFailure, error)
}

// Command records a succeeded evaluation and optionally smokes the image.
type Command struct {
	interfaces.UseCaseBaseCommand

	RepoID string
	Eval   evaluate.Response
	Log    output.Logger
}

// Response is the human note returned to the job log.
type Response struct {
	interfaces.UseCaseBaseResponse

	Note string
}
