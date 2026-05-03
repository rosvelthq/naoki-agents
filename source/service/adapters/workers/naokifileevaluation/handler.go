// Package naokifileevaluation is the driving adapter that turns a queued
// NAOKIFILE_EVALUATION [job.Job] into one (or several) attempts at
// resolving + building a repository's image.
//
// When a NAOKIFILE exists (committed blob or persisted virtual draft)
// the worker is a thin pipeline: resolve → parse → build → record.
// When neither source has bytes, the worker enters a bounded agentic
// loop: propose a draft via the LLM, validate,
// persist volatile→virtual via [persist_virtual_draft],
// build, and on failure feed structured [propose_naokifile.Feedback]
// back to the next propose attempt. On exhaustion the loop persists a
// Failed build row and completes the queue row terminally.
//
// Spec: .context/plan/IP-184/09-agentic-repo-evaluation-worker.md
//
//	.context/plan/IP-184/18-smoke-feedback-into-propose.md
package naokifileevaluation

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"naokiagents/service/adapters/workers"
	"naokiagents/service/core/application/tracing"
	persistvirtual "naokiagents/service/core/application/usecases/naokifile/persist_virtual_draft"
	"naokiagents/service/core/application/usecases/naokifile/resolve_for_repo"
	"naokiagents/service/core/application/usecases/repos/enqueue_evaluation"
	"naokiagents/service/core/application/usecases/repos/evaluate"
	"naokiagents/service/core/application/usecases/repos/propose_naokifile"
	domainlog "naokiagents/service/core/domain/log"
	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/domain/naokifile"
	"naokiagents/service/core/domain/naokifileattempt"
	"naokiagents/service/core/domain/repoimagebuild"
	"naokiagents/service/core/ports/output"
)

// DefaultMaxProposeAttempts caps agentic iterations per claimed job.
// Crash-class queue retries are governed by the queue's MaxAttempts
// independently of this counter.
const DefaultMaxProposeAttempts = 10

// Config tunes the handler. Zero values get defaults.
type Config struct {
	MaxProposeAttempts int
}

func (c Config) withDefaults() Config {
	if c.MaxProposeAttempts <= 0 {
		c.MaxProposeAttempts = DefaultMaxProposeAttempts
	}
	return c
}

// Local interfaces narrow the surface tests must mock.

type evaluator interface {
	Execute(ctx context.Context, cmd evaluate.Command) (evaluate.Response, error)
}

type proposer interface {
	Execute(ctx context.Context, cmd propose_naokifile.Command) (propose_naokifile.Response, error)
}

// SmokeFailure is the tool-class outcome of a project-level smoke run:
// the smoker itself was reachable and produced a verdict, but the
// project did not pass. The worker translates this into a
// [propose_naokifile.FeedbackSmokeFailed] block on the next attempt.
type SmokeFailure struct {
	// Workflow names the WORKFLOWS.SCRIPTS entry that broke
	// ("SETUP" or the configured smoke entry, e.g. "CHECK").
	Workflow string

	// LogTail is the last slice of script output. Bounded by the
	// smoker; the prompt template trims further if needed.
	LogTail string
}

// ErrAwaitingConfiguration marks the strict env/secrets gate shared with
// EXEC preflight: unresolved runtime declarations are terminal for this job
// (no agentic retry), because propose cannot fix missing project config.
var ErrAwaitingConfiguration = errors.New("awaiting_configuration")

// SmokeOrchestrator is an opt-in collaborator that runs the
// project-level smoke phase (step 16) after a build succeeds. It is
// responsible for cloning the workspace, resolving RUNTIME envs /
// secrets, calling the smoker, and persisting the verdict on the
// matching repo_image_builds row.
//
// The contract:
//   - Return (nil, nil) on smoke success.
//   - Return (nil, err) on crash-class failure (e.g.
//     [output.ErrRuntimeUnavailable]). The whole job retries.
//   - Return (*SmokeFailure, nil) on tool-class failure: smoke ran
//     end-to-end but the project did not pass. The worker turns this
//     into FeedbackSmokeFailed for the next propose attempt.
//
// A nil orchestrator disables smoke entirely (useful for environments
// without a configured runtime or vault).
type SmokeOrchestrator interface {
	// SmokeAfterBuild runs the project-level smoke phase once the
	// build has produced a digest. The caller passes the parsed
	// Naokifile and digest so the orchestrator does not re-parse or
	// re-resolve from the DB.
	SmokeAfterBuild(ctx context.Context, in SmokeAfterBuildInput) (*SmokeFailure, error)
}

// SmokeAfterBuildInput bundles everything the orchestrator needs to
// run smoke against a freshly-published image.
type SmokeAfterBuildInput struct {
	RepositoryID string
	Fingerprint  string
	Digest       string
	ImageRef     string
	Naokifile    naokifile.Naokifile
}

// Handler runs the NAOKIFILE_EVALUATION pipeline for one claimed job.
type Handler struct {
	evaluate evaluator
	propose  proposer
	parser   output.NaokifileParser
	// persistVirtual is the single explicit volatile → DB step for drafts
	// validated by propose (or future tool loops before build).
	persistVirtual *persistvirtual.UseCase
	builds         output.RepoImageBuildRepository
	attempts       output.NaokifileAttemptRepository // optional — nil disables per-attempt log
	smoke          SmokeOrchestrator                 // optional — nil disables smoke
	// agentLoop, when non-nil, replaces the propose_naokifile loop with a
	// container-based LLM agent that explores the cloned repo and iteratively
	// edits the NAOKIFILE using tools. See [Handler.WithAgentLoop].
	agentLoop *agentLoopDeps
	cfg Config
	log output.Logger
}

// New wires the handler without smoke or per-attempt logging.
func New(
	eval evaluator,
	prop proposer,
	parser output.NaokifileParser,
	virtuals output.NaokifileRepository,
	builds output.RepoImageBuildRepository,
	cfg Config,
) *Handler {
	return &Handler{
		evaluate:       eval,
		propose:        prop,
		parser:         parser,
		persistVirtual: persistvirtual.New(virtuals),
		builds:         builds,
		cfg:            cfg.withDefaults(),
	}
}

// NewWithSmoke wires the handler with an opt-in smoke orchestrator.
func NewWithSmoke(
	eval evaluator,
	prop proposer,
	parser output.NaokifileParser,
	virtuals output.NaokifileRepository,
	builds output.RepoImageBuildRepository,
	smoke SmokeOrchestrator,
	cfg Config,
) *Handler {
	h := New(eval, prop, parser, virtuals, builds, cfg)
	h.smoke = smoke
	return h
}

// WithAttempts attaches the per-attempt log repository and returns the
// receiver for chaining. Nil is allowed and disables persistence.
func (h *Handler) WithAttempts(a output.NaokifileAttemptRepository) *Handler {
	h.attempts = a
	return h
}

// WithLogger sets the handler-level logger used as the base for per-job correlation.
// Nil is a no-op.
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

var _ workers.Handler = (*Handler)(nil)

// Kind reports the queue kind this handler serves.
func (Handler) Kind() job.Kind { return job.KindNaokifileEvaluation }

// Handle drives the pipeline.
func (h *Handler) Handle(ctx context.Context, j job.Job) (workers.HandlerResult, error) {
	var p enqueue_evaluation.Payload
	if err := json.Unmarshal(j.Payload, &p); err != nil {
		return workers.HandlerResult{Status: job.StatusFailed, Note: fmt.Sprintf("payload: %v", err)}, nil
	}
	if p.RepositoryID == "" {
		return workers.HandlerResult{Status: job.StatusFailed, Note: "payload: empty repository_id"}, nil
	}

	ctx = tracing.WithLabels(ctx, "context", "job", "phase", "claim")
	ctx = tracing.WithFields(ctx,
		"job_id", j.ID,
		"kind", string(j.Kind),
		"attempt", j.Attempt,
		"repository_id", p.RepositoryID,
	)

	pipe := tracing.LoggerFromContext(ctx, h.svcLog()).With(domainlog.Field("pipeline", "naokifile_evaluation"))

	// Fast path: blob or pre-existing virtual draft is sufficient.
	tFast := time.Now()
	pipe.Log(domainlog.NewDebug("naokifile_eval: fast path starting"))
	note, terminal, err := h.tryEvaluate(ctx, pipe, p.RepositoryID)
	if terminal {
		pipe.Log(domainlog.NewInfo("naokifile_eval: completed via fast path",
			domainlog.Field("duration_ms", msSince(tFast)),
		))
		return workers.HandlerResult{Status: job.StatusSucceeded, Note: note}, nil
	}
	if err != nil && !errors.Is(err, resolve_for_repo.ErrNotFound) {
		if errors.Is(err, ErrAwaitingConfiguration) {
			return workers.HandlerResult{
				Status: job.StatusFailed,
				Note:   err.Error(),
			}, nil
		}
		pipe.Log(domainlog.NewWarn("naokifile_eval: fast path failed",
			domainlog.Fields("err", err, "duration_ms", msSince(tFast)),
		))
		return workers.HandlerResult{}, err
	}
	// Container-based agent loop: bootstrap → clone → volatile load → LLM tool loop.
	// Replaces propose_naokifile when the optional agent deps are wired.
	if h.agentLoop != nil {
		pipe.Log(domainlog.NewInfo("naokifile_eval: entering container agent loop",
			domainlog.Field("fast_path_ms", msSince(tFast)),
		))
		tAgent := time.Now()
		agentNote, agentTerminal, agentErr := h.runAgentLoop(ctx, pipe, p.RepositoryID, j.ID)
		if agentErr != nil {
			if errors.Is(agentErr, ErrAwaitingConfiguration) {
				return workers.HandlerResult{Status: job.StatusFailed, Note: agentErr.Error()}, nil
			}
			pipe.Log(domainlog.NewWarn("naokifile_eval: agent loop failed",
				domainlog.Fields("err", agentErr, "duration_ms", msSince(tAgent)),
			))
			return workers.HandlerResult{}, agentErr
		}
		if agentTerminal {
			pipe.Log(domainlog.NewInfo("naokifile_eval: agent loop succeeded",
				domainlog.Field("duration_ms", msSince(tAgent)),
			))
			return workers.HandlerResult{Status: job.StatusSucceeded, Note: agentNote}, nil
		}
		pipe.Log(domainlog.NewWarn("naokifile_eval: agent loop budget exhausted",
			domainlog.Field("duration_ms", msSince(tAgent)),
		))
		return workers.HandlerResult{
			Status: job.StatusFailed,
			Note:   fmt.Sprintf("container agent loop exhausted after %d attempts", h.cfg.MaxProposeAttempts),
		}, nil
	}

	pipe.Log(domainlog.NewInfo("naokifile_eval: entering agentic propose loop",
		domainlog.Fields("max_attempts", h.cfg.MaxProposeAttempts, "fast_path_ms", msSince(tFast)),
	))

	// Agentic loop: propose → persist_virtual_draft → evaluate → smoke, with typed
	// feedback fed forward and fingerprint dedup short-circuiting
	// repeats before any build.
	var (
		prevDraft    []byte
		feedback     propose_naokifile.Feedback
		seen         = map[string]struct{}{}
		lastFeedback propose_naokifile.Feedback // surfaced on budget exhaustion
	)
	for attempt := 1; attempt <= h.cfg.MaxProposeAttempts; attempt++ {
		loopLog := pipe.With(domainlog.Field("propose_attempt", attempt))
		tAttempt := time.Now()
		loopLog.Log(domainlog.NewInfo("naokifile_eval: propose iteration starting"))
		drafted, err := h.propose.Execute(ctx, propose_naokifile.Command{
			RepositoryID:   p.RepositoryID,
			PreviousDraft:  prevDraft,
			Feedback:       feedback,
			Log:            loopLog,
			ProposeAttempt: attempt,
		})
		if errors.Is(err, propose_naokifile.ErrInvalidDraft) {
			// LLM produced unparseable / invalid YAML. Re-prompt with
			// the raw draft and the validation error rather than
			// failing the job. Counts against the budget.
			feedback = propose_naokifile.Feedback{
				Kind:    propose_naokifile.FeedbackBuildFailed,
				Message: err.Error(),
			}
			lastFeedback = feedback
			prevDraft = drafted.Draft
			loopLog.Log(domainlog.NewInfo("naokifile_eval: invalid draft — retrying with feedback",
				domainlog.Field("duration_ms", msSince(tAttempt)),
			))
			h.recordAttempt(ctx, p.RepositoryID, j.ID, attempt, "", feedback)
			continue
		}
		if err != nil {
			// Drafting itself failed (LLM transport, snapshot fetch).
			// Crash-class so the queue retries.
			loopLog.Log(domainlog.NewWarn("naokifile_eval: propose failed",
				domainlog.Fields("duration_ms", msSince(tAttempt), "err", err),
			))
			return workers.HandlerResult{}, fmt.Errorf("propose attempt %d: %w", attempt, err)
		}

		// drafted.Draft is canonical (parse-clean, validate-clean) by
		// proposer construction; the parse here is defensive and feeds
		// the build's Fingerprint on failure.
		parsed, err := h.parser.Parse(ctx, drafted.Draft)
		if err != nil {
			loopLog.Log(domainlog.NewDebug("naokifile_eval: defensive parse failed after propose",
				domainlog.Field("err", err),
			))
			feedback = propose_naokifile.Feedback{
				Kind:    propose_naokifile.FeedbackBuildFailed,
				Message: fmt.Sprintf("parse: %v", err),
			}
			lastFeedback = feedback
			prevDraft = drafted.Draft
			h.recordAttempt(ctx, p.RepositoryID, j.ID, attempt, "", feedback)
			continue
		}

		fingerprint := naokifile.Fingerprint(parsed.Naokifile)

		// Dedupe: if this exact NAOKIFILE has already been tried in
		// this job, short-circuit before upsert/build/smoke.
		if _, dup := seen[fingerprint]; dup {
			priorMsg := lastFeedback.Message
			if priorMsg == "" {
				priorMsg = "(no prior detail)"
			}
			feedback = propose_naokifile.Feedback{
				Kind:    propose_naokifile.FeedbackDuplicateFingerprint,
				Message: priorMsg,
			}
			lastFeedback = feedback
			prevDraft = drafted.Draft
			loopLog.Log(domainlog.NewInfo("naokifile_eval: duplicate fingerprint — skipping build",
				domainlog.Fields("fingerprint_short", shortenFP(fingerprint), "duration_ms", msSince(tAttempt)),
			))
			h.recordAttempt(ctx, p.RepositoryID, j.ID, attempt, fingerprint, feedback)
			continue
		}
		seen[fingerprint] = struct{}{}

		if _, err := h.persistVirtual.Execute(ctx, persistvirtual.Command{
			RepoID:        p.RepositoryID,
			CanonicalYAML: drafted.Draft,
		}); err != nil {
			return workers.HandlerResult{}, fmt.Errorf("persist volatile→virtual_naokifile: %w", err)
		}
		loopLog.Log(domainlog.NewDebug("naokifile_eval: persisted draft to virtual_naokifiles",
			domainlog.Field("fingerprint_short", shortenFP(fingerprint)),
		))

		tEval := time.Now()
		note, terminal, smokeFailure, err := h.tryEvaluateWithSmoke(ctx, pipe, p.RepositoryID)
		if terminal {
			loopLog.Log(domainlog.NewInfo("naokifile_eval: evaluate+smoke succeeded",
				domainlog.Fields("duration_ms", msSince(tAttempt), "evaluate_phase_ms", msSince(tEval)),
			))
			h.recordAttempt(ctx, p.RepositoryID, j.ID, attempt, fingerprint, propose_naokifile.Feedback{})
			return workers.HandlerResult{Status: job.StatusSucceeded, Note: note}, nil
		}
		// Build / verify / smoke failed — record and loop.
		if errors.Is(err, ErrAwaitingConfiguration) {
			loopLog.Log(domainlog.NewInfo("naokifile_eval: terminal configuration gate",
				domainlog.Fields("duration_ms", msSince(tAttempt), "evaluate_phase_ms", msSince(tEval), "err", err),
			))
			return workers.HandlerResult{
				Status: job.StatusFailed,
				Note:   err.Error(),
			}, nil
		}
		loopLog.Log(domainlog.NewInfo("naokifile_eval: evaluate or smoke failed iteration",
			domainlog.Fields(
				"err", errString(err),
				"had_smoke_tool_failure", smokeFailure != nil,
				"duration_ms", msSince(tAttempt),
				"evaluate_phase_ms", msSince(tEval),
			),
		))
		_ = h.recordFailed(ctx, p.RepositoryID, fingerprint, naokifile.OriginDatabase, err)

		switch {
		case smokeFailure != nil:
			feedback = propose_naokifile.Feedback{
				Kind:     propose_naokifile.FeedbackSmokeFailed,
				Workflow: smokeFailure.Workflow,
				LogTail:  smokeFailure.LogTail,
				Message:  errString(err),
			}
		default:
			feedback = propose_naokifile.Feedback{
				Kind:    propose_naokifile.FeedbackBuildFailed,
				Message: errString(err),
			}
		}
		lastFeedback = feedback
		prevDraft = drafted.Draft
		h.recordAttempt(ctx, p.RepositoryID, j.ID, attempt, fingerprint, feedback)
	}

	pipe.Log(domainlog.NewWarn("naokifile_eval: agentic budget exhausted",
		domainlog.Fields("max_attempts", h.cfg.MaxProposeAttempts, "last_feedback_tail", shortenMsg(lastFeedback.Message, 300)),
	))
	return workers.HandlerResult{
		Status: job.StatusFailed,
		Note:   fmt.Sprintf("agentic budget exhausted after %d attempts: %s", h.cfg.MaxProposeAttempts, lastFeedback.Message),
	}, nil
}

// tryEvaluate is the blob/draft fast path: just evaluate + smoke, no
// dedup or feedback wiring.
func (h *Handler) tryEvaluate(ctx context.Context, lg output.Logger, repoID string) (note string, terminal bool, err error) {
	note, terminal, _, err = h.tryEvaluateWithSmoke(ctx, lg, repoID)
	return note, terminal, err
}

func shortenFP(fp string) string {
	if fp == "" {
		return ""
	}
	r := []rune(fp)
	if len(r) <= 28 {
		return fp
	}
	return string(r[:28]) + "…"
}

func shortenMsg(msg string, max int) string {
	if max <= 0 || msg == "" {
		return ""
	}
	r := []rune(msg)
	if len(r) <= max {
		return msg
	}
	return string(r[:max]) + "…"
}

// tryEvaluateWithSmoke runs the evaluate usecase, persists a
// Succeeded build row, then runs smoke (if wired). Returns:
//   - terminal=true with a non-empty note → caller marks job Succeeded
//   - terminal=false with smokeFailure!=nil → tool-class smoke failure;
//     err carries the failure detail for logging
//   - terminal=false with smokeFailure==nil → build/verify failed or
//     crash-class smoke; err is the cause
func (h *Handler) tryEvaluateWithSmoke(
	ctx context.Context,
	lg output.Logger,
	repoID string,
) (note string, terminal bool, smokeFailure *SmokeFailure, err error) {
	t0 := time.Now()
	out, err := h.evaluate.Execute(ctx, evaluate.Command{RepoID: repoID, Log: lg})
	if err != nil {
		lg.Log(domainlog.NewDebug("naokifile_eval: evaluate pipeline failed",
			domainlog.Fields("duration_ms", msSince(t0), "err", err),
		))
		return "", false, nil, err
	}
	lg.Log(domainlog.NewDebug("naokifile_eval: evaluate pipeline ok before persist build row",
		domainlog.Fields(
			"digest", string(out.Digest),
			"cached", out.Cached,
			"fingerprint_short", shortenFP(out.Fingerprint),
			"duration_ms", msSince(t0),
		),
	))

	build := repoimagebuild.Build{
		RepositoryID: repoID,
		Fingerprint:  out.Fingerprint,
		Digest:       string(out.Digest),
		Origin:       out.Origin,
		Status:       repoimagebuild.StatusSucceeded,
	}
	if _, perr := h.builds.Upsert(ctx, build); perr != nil {
		return "", false, nil, fmt.Errorf("persist succeeded build: %w", perr)
	}

	// Project-level smoke (step 16). Crash-class smoker failures
	// (ErrRuntimeUnavailable) propagate to the queue so the whole job
	// retries; tool-class smoke failures surface as *SmokeFailure for
	// the propose loop.
	if h.smoke != nil {
		ts := time.Now()
		lg.Log(domainlog.NewInfo("naokifile_eval: smoke_after_build starting",
			domainlog.Fields(
				"fingerprint_short", shortenFP(out.Fingerprint),
				"digest", string(out.Digest),
				"has_image_ref", out.ImageRef != "",
			),
		))
		fail, serr := h.smoke.SmokeAfterBuild(ctx, SmokeAfterBuildInput{
			RepositoryID: repoID,
			Fingerprint:  out.Fingerprint,
			Digest:       string(out.Digest),
			ImageRef:     out.ImageRef,
			Naokifile:    out.Naokifile,
		})
		if serr != nil {
			lg.Log(domainlog.NewWarn("naokifile_eval: smoke crash-class failure",
				domainlog.Fields("duration_ms", msSince(ts), "err", serr),
			))
			return "", false, nil, serr
		}
		if fail != nil {
			tail := shortenMsg(fail.LogTail, 400)
			lg.Log(domainlog.NewInfo("naokifile_eval: smoke tool failure",
				domainlog.Fields("workflow", fail.Workflow, "duration_ms", msSince(ts), "log_tail", tail),
			))
			return "", false, fail, fmt.Errorf("smoke failed in %s", fail.Workflow)
		}
		lg.Log(domainlog.NewInfo("naokifile_eval: smoke_after_build ok",
			domainlog.Field("duration_ms", msSince(ts)),
		))
	}

	cachedSuffix := ""
	if out.Cached {
		cachedSuffix = " (cached)"
	}
	return fmt.Sprintf("digest %s%s", out.Digest, cachedSuffix), true, nil, nil
}

func (h *Handler) recordFailed(ctx context.Context, repoID, fingerprint string, origin naokifile.Origin, cause error) error {
	if fingerprint == "" {
		return nil
	}
	build := repoimagebuild.Build{
		RepositoryID: repoID,
		Fingerprint:  fingerprint,
		Origin:       origin,
		Status:       repoimagebuild.StatusFailed,
		Error:        errString(cause),
	}
	_, err := h.builds.Upsert(ctx, build)
	return err
}

// recordAttempt writes one row to the per-attempt log if a repository
// is configured. Errors are swallowed — the log is observability, not
// load-bearing for correctness.
func (h *Handler) recordAttempt(
	ctx context.Context,
	repoID, jobID string,
	attempt int,
	fingerprint string,
	fb propose_naokifile.Feedback,
) {
	if h.attempts == nil {
		return
	}
	_ = h.attempts.Insert(ctx, naokifileattempt.Attempt{
		RepositoryID: repoID,
		JobID:        jobID,
		Attempt:      attempt,
		Fingerprint:  fingerprint,
		FeedbackKind: naokifileattempt.Kind(fb.Kind),
		FeedbackMsg:  fb.Message,
		Workflow:     fb.Workflow,
		LogTail:      fb.LogTail,
	})
}

func errString(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}
