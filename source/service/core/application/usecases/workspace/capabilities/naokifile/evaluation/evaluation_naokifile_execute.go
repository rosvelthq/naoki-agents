package evaluation

import (
	"context"
	"errors"
	"fmt"
	"time"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/library/tracing"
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
	var priorFailure string
	pipe.Log(domainlog.NewDebug("naokifile_eval: fast path starting"))
	note, terminal, err := u.tryEvaluate(ctx, pipe, p.RepositoryID)
	if terminal {
		pipe.Log(domainlog.NewInfo("naokifile_eval: completed via fast path",
			domainlog.Field("duration_ms", msSince(tFast)),
		))
		u.startProfile(ctx, pipe, cmd.JobID, cmd.OrganizationID, p.RepositoryID, profileTriggerFastPath)
		return Response{Status: job.LogStatusSucceeded, Note: note}, nil
	}
	if err != nil {
		if errors.Is(err, finalize.ErrAwaitingConfiguration) {
			return Response{Status: job.LogStatusFailed, Note: err.Error()}, nil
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
		priorFailure = priorFailureFor(err)
	}

	return u.runAgentLoop(ctx, pipe, p, cmd.JobID, cmd.OrganizationID, msSince(tFast), priorFailure)
}

func (u *UseCase) runAgentLoop(
	ctx context.Context,
	pipe output.Logger,
	p evalpayload.Payload,
	jobID string,
	organizationID string,
	fastPathMs int64,
	priorFailure string,
) (Response, error) {
	pipe.Log(domainlog.NewInfo("naokifile_eval: entering agent loop",
		domainlog.Field("fast_path_ms", fastPathMs),
	))
	tAgent := time.Now()
	agentRes, agentErr := u.agent.Execute(ctx, naokifileagent.Command{
		JobID: jobID, OrganizationID: organizationID, RepoID: p.RepositoryID, Log: pipe, PriorFailure: priorFailure,
	})
	if agentErr != nil {
		if errors.Is(agentErr, finalize.ErrAwaitingConfiguration) {
			return Response{Status: job.LogStatusFailed, Note: agentErr.Error()}, nil
		}
		if naokifileagent.IsUnworkable(agentErr) {
			pipe.Log(domainlog.NewWarn("naokifile_eval: repository inaccessible; marking job unworkable",
				domainlog.Fields("err", agentErr, "duration_ms", msSince(tAgent)),
			))
			return Response{Status: job.LogStatusUnworkable, Note: agentErr.Error()}, nil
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
		u.startProfile(ctx, pipe, jobID, organizationID, p.RepositoryID, profileTriggerAgent)
		return Response{Status: job.LogStatusSucceeded, Note: agentRes.Note}, nil
	}
	failNote := agentRes.FailureNote
	if failNote == "" {
		failNote = "agent loop exhausted set_naokifile budget"
	}
	pipe.Log(domainlog.NewWarn("naokifile_eval: agent loop budget exhausted",
		domainlog.Fields("duration_ms", msSince(tAgent), "note", failNote),
	))
	return Response{Status: job.LogStatusFailed, Note: failNote}, nil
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

// Which path succeeded, for the profile's log line.
const (
	profileTriggerFastPath = "fast_path"
	profileTriggerAgent    = "agent"
)

// startProfile hands a successfully evaluated repository to the profiler. It
// cannot change the evaluation's outcome: the profiler returns at once, and a
// panic in handing over is only logged.
func (u *UseCase) startProfile(ctx context.Context, lg output.Logger, jobID, organizationID, repositoryID, trigger string) {
	if u.profiler == nil {
		return
	}
	defer func() {
		if r := recover(); r != nil {
			lg.Log(domainlog.NewWarn("naokifile_eval: repository profile not started", domainlog.Field("panic", fmt.Sprint(r))))
		}
	}()
	u.profiler.StartProfile(ctx, naokifileagent.ProfileCommand{
		JobID: jobID, OrganizationID: organizationID, RepoID: repositoryID, Trigger: trigger, Log: lg,
	})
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
	// Missing or unparseable NAOKIFILE → authoring agent. So is an existing one
	// whose image build or smoke failed: the agent starts from it and the
	// failure instead of leaving the repository FAILED until someone edits it.
	if errors.Is(err, interfaces.ErrNaokifileNotFound) || errors.Is(err, evaluate.ErrParseNaokifile) {
		return true
	}
	var smoke *finalize.ErrSmokeToolFailure
	return errors.Is(err, evaluate.ErrBuildImage) || errors.As(err, &smoke)
}

// priorFailureFor is the agent's starting point: empty when there was simply
// no NAOKIFILE to evaluate.
func priorFailureFor(err error) string {
	if errors.Is(err, interfaces.ErrNaokifileNotFound) {
		return ""
	}
	return err.Error()
}
