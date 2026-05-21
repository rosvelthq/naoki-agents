// Package naokifileevaluation is the driving adapter that turns a queued
// NAOKIFILE_EVALUATION [job.Job] into one (or several) attempts at
// resolving + building a repository's image.
//
// When a NAOKIFILE exists (committed blob or persisted virtual draft)
// the worker is a thin pipeline: resolve → parse → build → record.
// Otherwise it runs [naokifileagent.UseCase] until build+smoke succeed or budget exhausts.
package naokifileevaluation

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"naokiagents/service/adapters/workers"
	"naokiagents/service/core/application/services/orchestration"
	"naokiagents/service/core/application/services/workspace"
	"naokiagents/service/core/application/tracing"
	evaluate "naokiagents/service/core/application/usecases/workspace/evaluate_repo"
	"naokiagents/service/core/application/usecases/workspace/finalize_repo_eval"
	naokifileagent "naokiagents/service/core/application/usecases/workspace/naokifileagent"
	"naokiagents/service/core/domain/job"
	domainlog "naokiagents/service/core/domain/log"
	"naokiagents/service/core/ports/output"
)

// DefaultMaxDoneFailures caps failed `done` tool attempts per job.
const DefaultMaxDoneFailures = 10

// Config tunes the handler. Zero values get defaults.
type Config struct {
	MaxDoneFailures int
}

func (c Config) withDefaults() Config {
	if c.MaxDoneFailures <= 0 {
		c.MaxDoneFailures = DefaultMaxDoneFailures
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

// New wires the handler. agent must be non-nil.
func New(
	eval evaluator,
	finalize finalizer,
	agent naokifileAgent,
	cfg Config,
) *Handler {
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

var _ workers.Handler = (*Handler)(nil)

func (Handler) Kind() job.Kind { return job.KindNaokifileEvaluation }

func (h *Handler) Handle(ctx context.Context, j job.Job) (workers.HandlerResult, error) {
	var p orchestration.Payload
	if err := json.Unmarshal(j.Payload, &p); err != nil {
		return workers.HandlerResult{Status: job.LogStatusFailed, Note: fmt.Sprintf("payload: %v", err)}, nil
	}
	if p.RepositoryID == "" {
		return workers.HandlerResult{Status: job.LogStatusFailed, Note: "payload: empty repository_id"}, nil
	}
	if h.agent == nil {
		return workers.HandlerResult{
			Status: job.LogStatusFailed,
			Note:   "agent loop is not configured",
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
		return workers.HandlerResult{Status: job.LogStatusSucceeded, Note: note}, nil
	}
	if err != nil {
		if errors.Is(err, finalize_repo_eval.ErrAwaitingConfiguration) {
			return workers.HandlerResult{Status: job.LogStatusFailed, Note: err.Error()}, nil
		}
		if errors.Is(err, output.ErrRuntimeUnavailable) || errors.Is(err, output.ErrInfrastructure) {
			return workers.HandlerResult{}, err
		}
		if !naokifileEvalFastPathRepairable(err) {
			return workers.HandlerResult{}, err
		}
		pipe.Log(domainlog.NewInfo("naokifile_eval: fast path failed, falling through to agent loop",
			domainlog.Fields("err", err, "duration_ms", msSince(tFast)),
		))
	}

	pipe.Log(domainlog.NewInfo("naokifile_eval: entering agent loop",
		domainlog.Field("fast_path_ms", msSince(tFast)),
	))
	tAgent := time.Now()
	agentRes, agentErr := h.agent.Execute(ctx, naokifileagent.Command{
		JobID: j.ID, RepoID: p.RepositoryID, Log: pipe,
	})
	if agentErr != nil {
		if errors.Is(agentErr, finalize_repo_eval.ErrAwaitingConfiguration) {
			return workers.HandlerResult{Status: job.LogStatusFailed, Note: agentErr.Error()}, nil
		}
		pipe.Log(domainlog.NewWarn("naokifile_eval: agent loop failed",
			domainlog.Fields("err", agentErr, "duration_ms", msSince(tAgent)),
		))
		return workers.HandlerResult{}, agentErr
	}
	if agentRes.Succeeded {
		pipe.Log(domainlog.NewInfo("naokifile_eval: agent loop succeeded",
			domainlog.Field("duration_ms", msSince(tAgent)),
		))
		return workers.HandlerResult{Status: job.LogStatusSucceeded, Note: agentRes.Note}, nil
	}
	pipe.Log(domainlog.NewWarn("naokifile_eval: agent loop budget exhausted",
		domainlog.Field("duration_ms", msSince(tAgent)),
	))
	return workers.HandlerResult{
		Status: job.LogStatusFailed,
		Note:   fmt.Sprintf("agent loop exhausted after %d done failures", h.cfg.MaxDoneFailures),
	}, nil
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
