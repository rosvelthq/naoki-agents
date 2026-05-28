// Package naokifileevaluation is the driving adapter that turns a queued
// NAOKIFILE_EVALUATION [job.Job] into one (or several) attempts at
// resolving + building a repository's image.
//
// When a NAOKIFILE exists (committed blob or persisted virtual draft)
// the worker is a thin pipeline: resolve → parse → build → record.
// Otherwise it runs the Hatsu agent loop ([naokifileagent.UseCase]) with
// exploration tools and the wide set_naokifile tool.
package naokifileevaluation

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/services/orchestration"
	"naokiagents/service/core/application/services/workspace"
	"naokiagents/service/core/application/library/tracing"
	evaluate "naokiagents/service/core/application/usecases/workspace/evaluate_repo"
	"naokiagents/service/core/application/usecases/workspace/finalize_repo_eval"
	naokifileagent "naokiagents/service/core/application/usecases/workspace/naokifileagent"
	"naokiagents/service/core/domain/job"
	domainlog "naokiagents/service/core/domain/log"
	"naokiagents/service/core/ports/output"
)

// DefaultMaxSetFailures caps failed set_naokifile tool attempts per agent job.
const DefaultMaxSetFailures = 10

// Config tunes the handler. Zero values get defaults.
type Config struct {
	MaxSetFailures int
}

func (c Config) withDefaults() Config {
	if c.MaxSetFailures <= 0 {
		c.MaxSetFailures = DefaultMaxSetFailures
	}
	return c
}

type evaluator interface {
	Execute(ctx context.Context, cmd evaluate.Command) (evaluate.Response, error)
}

type finalizer interface {
	Execute(ctx context.Context, cmd finalize_repo_eval.Command) (finalize_repo_eval.Response, error)
}

type naokifileAgent interface {
	Execute(ctx context.Context, cmd naokifileagent.Command) (naokifileagent.Response, error)
}

// Handler runs the NAOKIFILE_EVALUATION pipeline for one claimed job.
type Handler struct {
	evaluate evaluator
	finalize finalizer
	agent    naokifileAgent
	cfg      Config
	log      output.Logger
}

// New wires the handler. agent must be configured for the draft path.
func New(eval evaluator, finalize finalizer, agent naokifileAgent, cfg Config) *Handler {
	return &Handler{
		evaluate: eval,
		finalize: finalize,
		agent:    agent,
		cfg:      cfg.withDefaults(),
	}
}

func (h *Handler) WithLogger(l output.Logger) *Handler {
	if l != nil {
		h.log = l
	}
	return h
}

func (h *Handler) svcLog() output.Logger {
	if h.log != nil {
		return h.log
	}
	return output.Discard
}

var _ interfaces.WorkerHandler = (*Handler)(nil)

func (Handler) Kind() job.Kind { return job.KindNaokifileEvaluation }

func (h *Handler) IsHandleable(ctx context.Context, j job.Job) (interfaces.WorkerReadyResult, error) {
	return interfaces.WorkerReadyResult{Pass: true}, nil
}

func (h *Handler) Handle(ctx context.Context, j job.Job) (interfaces.WorkerHandlerResult, error) {
	var p orchestration.Payload
	if err := json.Unmarshal(j.Payload, &p); err != nil {
		return interfaces.WorkerHandlerResult{Status: job.LogStatusFailed, Note: fmt.Sprintf("payload: %v", err)}, nil
	}
	if p.RepositoryID == "" {
		return interfaces.WorkerHandlerResult{Status: job.LogStatusFailed, Note: "payload: empty repository_id"}, nil
	}
	if h.agent == nil {
		return interfaces.WorkerHandlerResult{
			Status: job.LogStatusFailed,
			Note:   "naokifile agent loop is not configured",
		}, nil
	}

	ctx = tracing.WithLabels(ctx, "context", "job", "phase", "claim")
	ctx = tracing.WithFields(ctx,
		"job_id", j.ID,
		"kind", string(j.Kind),
		"attempt", j.Attempt,
		"repository_id", p.RepositoryID,
	)
	pipe := tracing.LoggerFromContext(ctx, h.svcLog()).With(domainlog.Field("pipeline", "naokifile_evaluation"))

	tFast := time.Now()
	pipe.Log(domainlog.NewDebug("naokifile_eval: fast path starting"))
	note, terminal, err := h.tryEvaluate(ctx, pipe, p.RepositoryID)
	if terminal {
		pipe.Log(domainlog.NewInfo("naokifile_eval: completed via fast path",
			domainlog.Field("duration_ms", msSince(tFast)),
		))
		return interfaces.WorkerHandlerResult{Status: job.LogStatusSucceeded, Note: note}, nil
	}
	if err != nil {
		if errors.Is(err, finalize_repo_eval.ErrAwaitingConfiguration) {
			return interfaces.WorkerHandlerResult{Status: job.LogStatusFailed, Note: err.Error()}, nil
		}
		if errors.Is(err, output.ErrRuntimeUnavailable) || errors.Is(err, output.ErrInfrastructure) {
			return interfaces.WorkerHandlerResult{}, err
		}
		if !naokifileEvalFastPathRepairable(err) {
			return interfaces.WorkerHandlerResult{}, err
		}
		pipe.Log(domainlog.NewInfo("naokifile_eval: fast path failed, falling through to agent loop",
			domainlog.Fields("err", err, "duration_ms", msSince(tFast)),
		))
	}

	return h.runAgentLoop(ctx, pipe, p, j.ID, msSince(tFast))
}

func (h *Handler) runAgentLoop(
	ctx context.Context,
	pipe output.Logger,
	p orchestration.Payload,
	jobID string,
	fastPathMs int64,
) (interfaces.WorkerHandlerResult, error) {
	pipe.Log(domainlog.NewInfo("naokifile_eval: entering agent loop",
		domainlog.Fields("max_set_failures", h.cfg.MaxSetFailures, "fast_path_ms", fastPathMs),
	))
	tAgent := time.Now()
	agentRes, agentErr := h.agent.Execute(ctx, naokifileagent.Command{
		JobID: jobID, RepoID: p.RepositoryID, Log: pipe,
	})
	if agentErr != nil {
		if errors.Is(agentErr, finalize_repo_eval.ErrAwaitingConfiguration) {
			return interfaces.WorkerHandlerResult{Status: job.LogStatusFailed, Note: agentErr.Error()}, nil
		}
		if naokifileagent.IsUnworkable(agentErr) {
			pipe.Log(domainlog.NewWarn("naokifile_eval: repository inaccessible; marking job unworkable",
				domainlog.Fields("err", agentErr, "duration_ms", msSince(tAgent)),
			))
			return interfaces.WorkerHandlerResult{Status: job.LogStatusUnworkable, Note: agentErr.Error()}, nil
		}
		pipe.Log(domainlog.NewWarn("naokifile_eval: agent loop failed",
			domainlog.Fields("err", agentErr, "duration_ms", msSince(tAgent)),
		))
		return interfaces.WorkerHandlerResult{}, agentErr
	}
	if agentRes.Succeeded {
		pipe.Log(domainlog.NewInfo("naokifile_eval: agent loop succeeded",
			domainlog.Field("duration_ms", msSince(tAgent)),
		))
		return interfaces.WorkerHandlerResult{Status: job.LogStatusSucceeded, Note: agentRes.Note}, nil
	}
	failNote := agentRes.FailureNote
	if failNote == "" {
		failNote = fmt.Sprintf("agent loop exhausted after %d set_naokifile failures", h.cfg.MaxSetFailures)
	}
	pipe.Log(domainlog.NewWarn("naokifile_eval: agent loop budget exhausted",
		domainlog.Fields("duration_ms", msSince(tAgent), "note", failNote),
	))
	return interfaces.WorkerHandlerResult{Status: job.LogStatusFailed, Note: failNote}, nil
}

func (h *Handler) tryEvaluate(ctx context.Context, lg output.Logger, repoID string) (note string, terminal bool, err error) {
	t0 := time.Now()
	out, err := h.evaluate.Execute(ctx, evaluate.Command{RepoID: repoID, Log: lg})
	if err != nil {
		lg.Log(domainlog.NewDebug("naokifile_eval: evaluate pipeline failed",
			domainlog.Fields("duration_ms", msSince(t0), "err", err),
		))
		return "", false, err
	}
	fin, err := h.finalize.Execute(ctx, finalize_repo_eval.Command{RepoID: repoID, Eval: out, Log: lg})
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
	s := err.Error()
	return strings.Contains(s, "parse naokifile:") || strings.Contains(s, "build image:")
}
