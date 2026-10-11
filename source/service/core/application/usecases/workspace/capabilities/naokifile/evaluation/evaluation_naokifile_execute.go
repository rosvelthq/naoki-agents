package evaluation

import (
	"context"
	"errors"
	"fmt"
	"time"

	"naokiagents/service/core/application/library/tracing"
	"naokiagents/service/core/application/services/workspace"
	evalpayload "naokiagents/service/core/application/usecases/workspace/capabilities/naokifile/evaluation/library/payload"
	naokifileagent "naokiagents/service/core/application/usecases/workspace/capabilities/naokifile/run"
	evaluate "naokiagents/service/core/application/usecases/workspace/capabilities/repository/evaluate"
	"naokiagents/service/core/application/usecases/workspace/capabilities/repository/finalize"
	"naokiagents/service/core/domain/job"
	domainlog "naokiagents/service/core/domain/log"
	"naokiagents/service/core/ports/output"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	p, err := evalpayload.DecodePayload(cmd.Payload)
	if err != nil {
		return Response{Status: job.LogStatusFailed, Note: fmt.Sprintf("payload: %v", err)}, nil
	}
	if u.agent == nil {
		return Response{
			Status: job.LogStatusFailed,
			Note:   "naokifile agent loop is not configured",
		}, nil
	}

	ctx = tracing.WithLabels(ctx, "context", "job", "phase", "claim")
	ctx = tracing.WithFields(ctx,
		"job_id", cmd.JobID,
		"kind", string(job.KindNaokifileEvaluation),
		"attempt", cmd.Attempt,
		"repository_id", p.RepositoryID,
	)
	pipe := tracing.LoggerFromContext(ctx, u.svcLog()).With(domainlog.Field("pipeline", "naokifile_evaluation"))

	tFast := time.Now()
	pipe.Log(domainlog.NewDebug("naokifile_eval: fast path starting"))
	note, terminal, err := u.tryEvaluate(ctx, pipe, p.RepositoryID)
	if terminal {
		pipe.Log(domainlog.NewInfo("naokifile_eval: completed via fast path",
			domainlog.Field("duration_ms", msSince(tFast)),
		))
		return Response{Status: job.LogStatusSucceeded, Note: note}, nil
	}
	// The smoke output of the fast-path failure is the most concrete evidence
	// this job will produce; the agent loop that follows reports notes only.
	// Carry it so a terminal FAILED can show why instead of just failing.
	smokeTail := smokeLogTail(err)
	if err != nil {
		if errors.Is(err, finalize.ErrAwaitingConfiguration) {
			return Response{Status: job.LogStatusFailed, Note: err.Error(), LogTail: smokeTail}, nil
		}
		if errors.Is(err, output.ErrRuntimeUnavailable) || errors.Is(err, output.ErrInfrastructure) {
			return Response{}, err
		}
		if !naokifileEvalFastPathRepairable(err) {
			return Response{}, err
		}
		pipe.Log(domainlog.NewInfo("naokifile_eval: fast path failed, falling through to agent loop",
			domainlog.Fields("err", err, "duration_ms", msSince(tFast)),
		))
	}

	return u.runAgentLoop(ctx, pipe, p, cmd.JobID, msSince(tFast), smokeTail)
}

func (u *UseCase) runAgentLoop(
	ctx context.Context,
	pipe output.Logger,
	p evalpayload.Payload,
	jobID string,
	fastPathMs int64,
	smokeTail string,
) (Response, error) {
	pipe.Log(domainlog.NewInfo("naokifile_eval: entering agent loop",
		domainlog.Field("fast_path_ms", fastPathMs),
	))
	tAgent := time.Now()
	agentRes, agentErr := u.agent.Execute(ctx, naokifileagent.Command{
		JobID: jobID, RepoID: p.RepositoryID, Log: pipe,
	})
	if agentErr != nil {
		if errors.Is(agentErr, finalize.ErrAwaitingConfiguration) {
			return Response{Status: job.LogStatusFailed, Note: agentErr.Error(), LogTail: agentSmokeTail(agentErr, smokeTail)}, nil
		}
		if naokifileagent.IsUnworkable(agentErr) {
			pipe.Log(domainlog.NewWarn("naokifile_eval: repository inaccessible; marking job unworkable",
				domainlog.Fields("err", agentErr, "duration_ms", msSince(tAgent)),
			))
			return Response{Status: job.LogStatusUnworkable, Note: agentErr.Error(), LogTail: agentSmokeTail(agentErr, smokeTail)}, nil
		}
		pipe.Log(domainlog.NewWarn("naokifile_eval: agent loop failed",
			domainlog.Fields("err", agentErr, "duration_ms", msSince(tAgent)),
		))
		return Response{}, agentErr
	}
	if agentRes.Succeeded {
		pipe.Log(domainlog.NewInfo("naokifile_eval: agent loop succeeded",
			domainlog.Field("duration_ms", msSince(tAgent)),
		))
		return Response{Status: job.LogStatusSucceeded, Note: agentRes.Note}, nil
	}
	failNote := agentRes.FailureNote
	if failNote == "" {
		failNote = "agent loop exhausted set_naokifile budget"
	}
	pipe.Log(domainlog.NewWarn("naokifile_eval: agent loop budget exhausted",
		domainlog.Fields("duration_ms", msSince(tAgent), "note", failNote),
	))
	return Response{Status: job.LogStatusFailed, Note: failNote, LogTail: smokeTail}, nil
}

// smokeLogTail extracts the redacted smoke output from a tool-class smoke
// failure. Any other error carries no logs worth showing.
func smokeLogTail(err error) string {
	var smoke *finalize.ErrSmokeToolFailure
	if errors.As(err, &smoke) && smoke != nil {
		return smoke.LogTail
	}
	return ""
}

// agentSmokeTail prefers a smoke failure raised inside the agent loop and falls
// back to the one the fast path already produced.
func agentSmokeTail(agentErr error, fallback string) string {
	if tail := smokeLogTail(agentErr); tail != "" {
		return tail
	}
	return fallback
}

func (u *UseCase) tryEvaluate(ctx context.Context, lg output.Logger, repoID string) (note string, terminal bool, err error) {
	t0 := time.Now()
	out, err := u.evaluate.Execute(ctx, evaluate.Command{RepoID: repoID, Log: lg})
	if err != nil {
		lg.Log(domainlog.NewDebug("naokifile_eval: evaluate pipeline failed",
			domainlog.Fields("duration_ms", msSince(t0), "err", err),
		))
		return "", false, err
	}
	fin, err := u.finalize.Execute(ctx, finalize.Command{RepoID: repoID, Eval: out, Log: lg})
	if err != nil {
		return "", false, err
	}
	return fin.Note, true, nil
}

func msSince(start time.Time) int64 {
	if start.IsZero() {
		return 0
	}
	d := time.Since(start)
	if d < 0 {
		return 0
	}
	return d.Milliseconds()
}

func naokifileEvalFastPathRepairable(err error) bool {
	if errors.Is(err, workspace.ErrNotFound) {
		return true
	}
	return errors.Is(err, evaluate.ErrParseNaokifile) || errors.Is(err, evaluate.ErrBuildImage)
}
