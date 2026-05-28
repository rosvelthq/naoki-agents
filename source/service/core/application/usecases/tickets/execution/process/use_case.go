// Package process runs the EXECUTION pre-loop step (setup, agent loop, diff).
// Spec: .context/plan/IP-184/22-flow-workers/08-execution-process.md
package process

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"maps"
	"sync"

	"naokiagents/service/core/application/interfaces"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	ticketmove "naokiagents/service/core/application/services/ticketmove"
	resolveenv "naokiagents/service/core/application/services/projects"
	resolvenaokifile "naokiagents/service/core/application/services/workspace"
	"naokiagents/service/core/application/tracing"
	exechelpers "naokiagents/service/core/application/usecases/tickets/execution/process/helpers"
	"naokiagents/service/core/application/usecases/workspace/posix_shell_steps"
	broadcastutil "naokiagents/service/core/application/utilities/broadcast"
	ticketloop "naokiagents/service/core/application/utilities/agentloop/ticketloop"
	agentlooptools "naokiagents/service/core/application/utilities/tools"
	fsapplypatch "naokiagents/service/core/application/utilities/tools/namespaces/fs/applypatch"
	fseditfile "naokiagents/service/core/application/utilities/tools/namespaces/fs/editfile"
	fsfindfiles "naokiagents/service/core/application/utilities/tools/namespaces/fs/findfiles"
	fsgrep "naokiagents/service/core/application/utilities/tools/namespaces/fs/grep"
	fslistdir "naokiagents/service/core/application/utilities/tools/namespaces/fs/listdir"
	fsreadfile "naokiagents/service/core/application/utilities/tools/namespaces/fs/readfile"
	fswritefile "naokiagents/service/core/application/utilities/tools/namespaces/fs/writefile"
	gitcommit "naokiagents/service/core/application/utilities/tools/namespaces/git/gitcommit"
	gitdiff "naokiagents/service/core/application/utilities/tools/namespaces/git/gitdiff"
	gitlog "naokiagents/service/core/application/utilities/tools/namespaces/git/gitlog"
	gitstatus "naokiagents/service/core/application/utilities/tools/namespaces/git/gitstatus"
	shellrun "naokiagents/service/core/application/utilities/tools/namespaces/shell/run"
	virtualaskclarification "naokiagents/service/core/application/utilities/tools/namespaces/virtual/askclarification"
	virtualdone "naokiagents/service/core/application/utilities/tools/namespaces/virtual/done"
	virtualgiveup "naokiagents/service/core/application/utilities/tools/namespaces/virtual/giveup"
	virtualreportblocked "naokiagents/service/core/application/utilities/tools/namespaces/virtual/reportblocked"
	virtualreportproblem "naokiagents/service/core/application/utilities/tools/namespaces/virtual/reportproblem"
	webhttprequest "naokiagents/service/core/application/utilities/tools/namespaces/web/httprequest"
	"naokiagents/service/core/application/utilities/tools/namespaces/web/webfetch"
	"naokiagents/service/core/application/utilities/tools/namespaces/web/websearch"
	domainlog "naokiagents/service/core/domain/log"
	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/domain/naokifile"
	"naokiagents/service/core/domain/repoimagebuild"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/domain/ticketexecution"
	"naokiagents/service/core/domain/vcs"
	"naokiagents/service/core/ports/output"
)

// Config tunes the process step.
type Config struct {
	// ImageRefHost + ImageRefRepo, when both set, prefix the digest
	// from `repo_image_builds` to form a fully-qualified ImageRef
	// (`host/repo@sha256:...`). Required for the local-registry /
	// docker builder; the ECS builder writes ImageRef-shaped digests
	// directly and may leave both empty.
	ImageRefHost string
	ImageRefRepo string

	// CPU, Memory, Disk caps for the execution environment.
	CPUCores      float64
	MemoryBytes   uint64
	DiskSizeBytes uint64

	// SetupTimeout caps the NAOKIFILE SETUP script.
	SetupTimeout time.Duration
}

// Default* are the plan-08 baseline; bootstrap may override.
const (
	DefaultCPUCores      = 2.0
	DefaultMemoryBytes   = 4 << 30  // 4 GiB
	DefaultDiskSizeBytes = 10 << 30 // 10 GiB
	DefaultSetupTimeout  = 10 * time.Minute
)

func (c Config) withDefaults() Config {
	if c.CPUCores == 0 {
		c.CPUCores = DefaultCPUCores
	}
	if c.MemoryBytes == 0 {
		c.MemoryBytes = DefaultMemoryBytes
	}
	if c.DiskSizeBytes == 0 {
		c.DiskSizeBytes = DefaultDiskSizeBytes
	}
	if c.SetupTimeout == 0 {
		c.SetupTimeout = DefaultSetupTimeout
	}
	return c
}

// UseCase orchestrates the EXECUTION pre-loop phase: pre-flight,
// environment, SETUP, loop, diff capture. The agentic loop is
// injected — this package has no LLM dependency.
type UseCase struct {
	envProvider   output.EnvironmentsProvider
	vcs           output.VCSProviderRegistry
	tickets       output.TicketRepository
	trackers      output.TicketTrackerRepository
	links         output.VCSRepositoryLinkRepository
	installations output.VCSInstallationRepository
	imageBuilds   output.RepoImageBuildRepository
	naokifileRes  resolvenaokifile.Service
	naokifilePars output.NaokifileParser
	envResolver   resolveenv.Service
	projectEnvs   output.ProjectEnvRepository
	loop          agentloopsvc.AgentLoop
	broadcast     interfaces.BroadcastService
	llm           output.LLMClient
	webSearch     output.WebSearchProvider
	webFetch      output.WebFetchProvider
	shellUC       *posix_shell_steps.UseCase
	ticketMove         ticketmove.TicketMoveService
	log           output.Logger
	cfg           Config
	now           func() time.Time
}

var _ interfaces.UseCase[Command, Result] = (*UseCase)(nil)

// NewUseCase wires every collaborator. All ports are required.
// log may be nil (falls back to slog.Default).
func NewUseCase(
	envProvider output.EnvironmentsProvider,
	vcs output.VCSProviderRegistry,
	tickets output.TicketRepository,
	trackers output.TicketTrackerRepository,
	links output.VCSRepositoryLinkRepository,
	installations output.VCSInstallationRepository,
	imageBuilds output.RepoImageBuildRepository,
	naokifileRes resolvenaokifile.Service,
	naokifilePars output.NaokifileParser,
	envResolver resolveenv.Service,
	projectEnvs output.ProjectEnvRepository,
	loop agentloopsvc.AgentLoop,
	broadcast interfaces.BroadcastService,
	llm output.LLMClient,
	webSearch output.WebSearchProvider,
	webFetch output.WebFetchProvider,
	ticketMove ticketmove.TicketMoveService,
	cfg Config,
) *UseCase {
	return &UseCase{
		envProvider:   envProvider,
		vcs:           vcs,
		tickets:       tickets,
		trackers:      trackers,
		links:         links,
		installations: installations,
		imageBuilds:   imageBuilds,
		naokifileRes:  naokifileRes,
		naokifilePars: naokifilePars,
		envResolver:   envResolver,
		projectEnvs:   projectEnvs,
		loop:          loop,
		broadcast:     broadcast,
		llm:           llm,
		webSearch:     webSearch,
		webFetch:      webFetch,
		ticketMove:         ticketMove,
		shellUC:       posix_shell_steps.NewUseCase(),
		log:           output.Discard,
		cfg:           cfg.withDefaults(),
		now:           time.Now,
	}
}

// WithLogger sets the logger used for structured output. Returns the receiver for chaining.
// TODO: remove this sht
func (u *UseCase) WithLogger(l output.Logger) *UseCase {
	if l != nil {
		u.log = l
	}
	return u
}

// resolved is the in-memory bundle the execute loop carries between
// helpers; keeps the main Execute body readable.
type resolved struct {
	ticket     *ticket.Ticket
	projectID  string
	workspaces []workspaceEnv
}

// workspaceEnv is the per-repo bundle preflight produces — one entry
// per project repo. The runtime brings up one environment per workspace
// and the agent acts on any of them via the `workspace` tool argument.
type workspaceEnv struct {
	repo            vcs.Repository
	owner           string
	name            string
	shortName       string // owner-less repo name, used as the workspace key
	branch          string
	provider        output.VCSProvider
	installationRID string
	build           *repoimagebuild.Build
	naoki           naokifile.Naokifile
	env             *resolveenv.ResolvedRuntime
}

// Execute drives the pre-loop phase end-to-end.
//
// Errors after pre-flight return a Result with a terminal-status
// Attempt and a nil error so the worker handler hands the row to apply
// for persistence; only infra failures during pre-flight (DB lookups,
// NAOKIFILE parse) propagate as Go errors and let the pool decide
// retry vs Failed.
func (u *UseCase) Execute(ctx context.Context, cmd Command) (Result, error) {
	if cmd.JobID == "" {
		return Result{}, errors.New("processexecution: JobID is required")
	}
	if cmd.TicketID == "" {
		return Result{}, errors.New("processexecution: TicketID is required")
	}

	r, gateErr, err := u.preflight(ctx, cmd)
	if err != nil {
		return Result{}, err
	}
	if gateErr != nil {
		tracing.LoggerFromContext(ctx, u.log).Log(domainlog.NewWarn("execution preflight gate failed",
			domainlog.Fields("job_id", cmd.JobID, "ticket_id", cmd.TicketID, "reason", gateErr.Reason, "note", gateErr.Note)))
		return u.terminalGate(ctx, cmd, r, gateErr)
	}
	// Insert RUNNING row before any side effects so a crash is
	// recoverable by the reaper.
	_ = u.broadcast.Publish(ctx, broadcastutil.TicketJobUpdate{
		TicketIDs: []string{cmd.TicketID}, JobID: cmd.JobID, JobKind: string(job.KindExecution), Action: broadcastutil.ActionOpeningAttempt,
	})
	att, err := u.openAttempt(ctx, cmd)
	if err != nil {
		return Result{}, err
	}

	finished, err := u.runWithEnvironments(ctx, cmd, r, att)
	if err != nil {
		return Result{}, err
	}
	return finished, nil
}

// preflight resolves topology + naokifile + envs and runs the gates
// described in plan-08 step 2. Returns:
//   - (r, nil, nil) on success;
//   - (r, gateErr, nil) when a gate failed (terminal Failed run);
//   - (r, nil, err) for infra failures.
func (u *UseCase) preflight(ctx context.Context, cmd Command) (*resolved, *gateFailure, error) {
	_ = u.broadcast.Publish(ctx, broadcastutil.TicketJobUpdate{
		TicketIDs: []string{cmd.TicketID}, JobID: cmd.JobID, JobKind: string(job.KindExecution), Action: broadcastutil.ActionResolvingWorkspaces,
	})
	tk, err := u.tickets.GetByID(ctx, cmd.TicketID)
	if err != nil {
		return nil, nil, fmt.Errorf("get ticket: %w", err)
	}
	if tk == nil {
		return nil, nil, fmt.Errorf("ticket not found: %s", cmd.TicketID)
	}
	r := &resolved{ticket: tk}

	tracker, err := u.trackers.GetByID(ctx, tk.TicketTrackerID)
	if err != nil {
		return r, nil, fmt.Errorf("get tracker: %w", err)
	}
	if tracker == nil {
		return r, nil, fmt.Errorf("tracker not found: %s", tk.TicketTrackerID)
	}
	r.projectID = tracker.ProjectID

	repoLinks, err := u.links.ListByProjectWithRepo(ctx, r.projectID)
	if err != nil {
		return r, nil, fmt.Errorf("list repo links: %w", err)
	}
	if len(repoLinks) == 0 {
		return r, nil, errors.New("project has no linked repositories")
	}

	envOverrides, err := u.collectProjectEnvs(ctx, r.projectID)
	if err != nil {
		return r, nil, fmt.Errorf("project envs: %w", err)
	}

	r.workspaces = make([]workspaceEnv, 0, len(repoLinks))
	for _, row := range repoLinks {
		link, repo := row.Link, row.Repository
		owner, name, err := splitFullName(repo.FullName)
		if err != nil {
			return r, nil, fmt.Errorf("link %s: %w", link.ID, err)
		}
		ws := workspaceEnv{
			repo:      repo,
			owner:     owner,
			name:      name,
			shortName: name,
		}
		ws.branch = link.DefaultBranch
		if ws.branch == "" {
			ws.branch = "main"
		}

		inst, err := u.installations.GetByID(ctx, repo.InstallationID)
		if err != nil {
			return r, nil, fmt.Errorf("get installation %s: %w", repo.InstallationID, err)
		}
		if inst == nil {
			return r, nil, fmt.Errorf("installation %s not found", repo.InstallationID)
		}
		provider, err := u.vcs.ForInstallation(ctx, inst.InstallationRID)
		if err != nil {
			return r, nil, fmt.Errorf("vcs provider: %w", err)
		}
		ws.provider = provider
		ws.installationRID = inst.InstallationRID

		// Gate 1 (per-repo): SUCCEEDED repo image.
		build, err := u.imageBuilds.GetLatest(ctx, repo.ID)
		if err != nil {
			return r, nil, fmt.Errorf("repo image lookup %s: %w", repo.FullName, err)
		}
		if build == nil || build.Status != repoimagebuild.StatusSucceeded || build.Digest == "" {
			return r, &gateFailure{
				Reason: ticketexecution.StoppedReasonNoRepoImage,
				Note:   fmt.Sprintf("no succeeded repo image build for %s", repo.FullName),
			}, nil
		}
		ws.build = build

		// Resolve NAOKIFILE (committed > virtual) per repo.
		nfBytes, err := u.naokifileRes.Resolve(ctx, repo.ID)
		if err != nil {
			return r, &gateFailure{
				Reason: ticketexecution.StoppedReasonSetupFailed,
				Note:   fmt.Sprintf("resolve naokifile for %s: %v", repo.FullName, err),
			}, nil
		}
		parsed, err := u.naokifilePars.Parse(ctx, nfBytes.Content)
		if err != nil {
			return r, &gateFailure{
				Reason: ticketexecution.StoppedReasonSetupFailed,
				Note:   fmt.Sprintf("parse naokifile for %s: %v", repo.FullName, err),
			}, nil
		}
		ws.naoki = parsed.Naokifile

		// Gate 2 (per-repo): envs + secrets resolve.
		envRes, err := u.envResolver.ResolveRuntime(ctx, resolveenv.ResolveRuntimeInput{
			ProjectID:       r.projectID,
			Image:           ws.naoki.Image,
			Runtime:         ws.naoki.Workflows.Runtime,
			PerJobOverrides: envOverrides,
		})
		if err != nil {
			return r, nil, fmt.Errorf("resolve runtime env for %s: %w", repo.FullName, err)
		}
		if len(envRes.UnresolvedRefs) > 0 || len(envRes.UnboundEnvVars) > 0 {
			return r, &gateFailure{
				Reason: ticketexecution.StoppedReasonSetupFailed,
				Note: fmt.Sprintf("awaiting_configuration for %s: missing_secrets=%v unbound_envs=%v",
					repo.FullName, envRes.UnresolvedRefs, envRes.UnboundEnvVars),
			}, nil
		}
		ws.env = envRes

		r.workspaces = append(r.workspaces, ws)
	}

	return r, nil, nil
}

// collectProjectEnvs flattens the project_envs table into the per-job
// overrides scope. The vault is consumed by the env resolver itself —
// here we only need cleartext non-secret envs.
func (u *UseCase) collectProjectEnvs(ctx context.Context, projectID string) (map[string]string, error) {
	envs, err := u.projectEnvs.ListByProject(ctx, projectID)
	if err != nil {
		return nil, err
	}
	out := make(map[string]string, len(envs))
	for _, e := range envs {
		out[e.Name] = e.Value
	}
	return out, nil
}

// gateFailure carries a pre-flight gate verdict for terminal-fail handling.
type gateFailure struct {
	Reason ticketexecution.StoppedReason
	Note   string
}

// terminalGate produces a terminal Failed Result that apply will persist.
// Used for pre-flight gate failures only.
func (u *UseCase) terminalGate(ctx context.Context, cmd Command, r *resolved, g *gateFailure) (Result, error) {
	startedAt := u.now()
	completedAt := startedAt
	att := ticketexecution.Attempt{
		ID:            newAttemptID(),
		TicketID:      cmd.TicketID,
		JobID:         cmd.JobID,
		Status:        ticketexecution.StatusFailed,
		StartedAt:     startedAt,
		StoppedReason: g.Reason,
		CompletedAt:   &completedAt,
	}

	var purpose ticket.Purpose = ticket.PurposeImplementation
	if r != nil && r.ticket != nil {
		purpose = r.ticket.Purpose
	}
	return Result{
		JobID:         cmd.JobID,
		Attempt:       att,
		FinalMessage:  g.Note,
		TicketPurpose: purpose,
	}, nil
}

// openAttempt synthesizes an in-memory RUNNING attempt and moves the
// ticket to DOING so the UI reflects that the agent is actively working.
// In the new flow the running state lives in orc_jobs (out of scope this
// iteration) — we only retain the loop-level Attempt struct so the apply
// step can fold it into a single tkt_events row.
func (u *UseCase) openAttempt(ctx context.Context, cmd Command) (ticketexecution.Attempt, error) {
	att := ticketexecution.Attempt{
		ID:        newAttemptID(),
		TicketID:  cmd.TicketID,
		JobID:     cmd.JobID,
		Status:    ticketexecution.StatusRunning,
		StartedAt: u.now(),
	}

	t, err := u.tickets.GetByID(ctx, cmd.TicketID)
	if err != nil {
		return att, fmt.Errorf("get ticket for DOING transition: %w", err)
	}
	if t != nil && u.ticketMove != nil {
		tracker, err := u.trackers.GetByID(ctx, t.TicketTrackerID)
		if err != nil {
			return att, fmt.Errorf("get tracker: %w", err)
		}
		if tracker == nil {
			return att, fmt.Errorf("tracker not found: %s", t.TicketTrackerID)
		}
		running := ticket.AgenticRunning
		if _, err := u.ticketMove.Move(ctx, tracker.OrganizationID, cmd.TicketID, ticket.MoveCommand{
			Status:    ticket.StatusInProgress,
			Substatus: string(ticket.StatusInProgress),
			Agentic:   &running,
			Actor:     ticket.Actor{Kind: ticket.ActorBot, Name: string(job.KindExecution)},
			Reason:    "execution job started",
		}); err != nil {
			return att, fmt.Errorf("ticket %s: move running: %w", cmd.TicketID, err)
		}
	}
	return att, nil
}

func (u *UseCase) branchName(ticketID string) string {
	// v1 has no count API; the branch name is human-aiding only and the
	// JobID suffix guarantees uniqueness under retries.
	return fmt.Sprintf("naoki/exec/%s/1", ticketID)
}

// workspaceSession bundles a bootstrapped environment with the
// workspaceEnv it was started for. The session must be Close()'d.
type workspaceSession struct {
	env         workspaceEnv
	environment output.Environment
	branchName  string
	baseSHA     string
}

// runWithEnvironments brings up one environment per workspace, runs the
// agentic loop across all of them, then captures + pushes per workspace.
// Bootstrap or setup failure on any workspace fails the whole attempt;
// per-workspace push failures only downgrade that workspace's outcome.
func (u *UseCase) runWithEnvironments(ctx context.Context, cmd Command, r *resolved,
	att ticketexecution.Attempt,
) (Result, error) {
	purpose := r.ticket.Purpose
	branchName := u.branchName(cmd.TicketID)

	if u.envProvider == nil {
		return u.failAttempt(att, ticketexecution.StoppedReasonSetupFailed,
			"environments provider not configured", purpose, nil)
	}
	group := u.envProvider.NewGroup()
	defer func() { _ = group.Disconnect() }()

	sessions, err := u.bootstrapEnvironments(ctx, cmd, group, r, branchName)
	if err != nil {
		return u.failAttempt(att, ticketexecution.StoppedReasonSetupFailed,
			err.Error(), purpose, nil)
	}

	catalog := make([]exechelpers.WorkspaceCatalogEntry, 0, len(sessions))
	for _, s := range sessions {
		catalog = append(catalog, exechelpers.WorkspaceCatalogEntry{
			Name:          s.env.shortName,
			FullName:      s.env.repo.FullName,
			DefaultBranch: s.env.branch,
			Workflows:     workflowNames(s.env.naoki),
		})
	}

	_ = u.broadcast.Publish(ctx, broadcastutil.TicketJobUpdate{
		TicketIDs: []string{cmd.TicketID}, JobID: cmd.JobID, JobKind: string(job.KindExecution), Action: broadcastutil.ActionEnteringAgentLoop,
	})
	host := agentlooptools.NewHost(group)
	if u.loop == nil {
		outcomes := outcomesAtBase(att.ID, sessions, branchName)
		return u.failAttempt(att, ticketexecution.StoppedReasonProviderError,
			"agent loop is not configured", purpose, outcomes)
	}
	loopEvents := ticketloop.BroadcastRunEvents(u.broadcast, []string{cmd.TicketID}, cmd.JobID, string(job.KindExecution))
	loopRes, err := u.loop.Run(ctx, agentloopsvc.RunInput{
		Conversation: exechelpers.BuildExecutionConversation(r.ticket, "", catalog),
		Tools: []agentloopsvc.Tool{
			fsreadfile.New(host),
			fseditfile.New(host),
			fswritefile.New(host),
			fsapplypatch.New(host),
			fslistdir.New(host),
			fsfindfiles.New(host),
			fsgrep.New(host),
			shellrun.New(host),
			gitstatus.New(host),
			gitdiff.New(host),
			gitlog.New(host),
			gitcommit.New(host),
			webhttprequest.New(host),
			websearch.New(u.webSearch),
			webfetch.New(u.webFetch),
			virtualdone.New(),
			virtualgiveup.New(),
			virtualaskclarification.New(),
			virtualreportblocked.New(),
			virtualreportproblem.New(),
		},
		LLMClient: u.llm,
		Events:    &loopEvents,
	})
	if err != nil {
		outcomes := outcomesAtBase(att.ID, sessions, branchName)
		return u.failAttempt(att, ticketexecution.StoppedReasonProviderError,
			fmt.Sprintf("loop: %v", err), purpose, outcomes)
	}

	completedAt := u.now()
	stopped := ticketexecution.StoppedReason(loopRes.StopReason)
	att.Status = statusForReason(stopped)
	att.IterationCount = loopRes.IterationCount
	att.TokensUsed = loopRes.TokensUsed
	att.CostUSD = loopRes.CostUSD
	att.StoppedReason = stopped
	att.CompletedAt = &completedAt

	outcomes := make([]ticketexecution.WorkspaceOutcome, 0, len(sessions))
	finalMessage := loopRes.FinalMessage
	_ = u.broadcast.Publish(ctx, broadcastutil.TicketJobUpdate{
		TicketIDs: []string{cmd.TicketID}, JobID: cmd.JobID, JobKind: string(job.KindExecution), Action: broadcastutil.ActionCapturingChanges,
	})
	var pushedPhase bool
	for _, s := range sessions {
		diff, headSHA := u.captureDiff(ctx, s.environment, s.baseSHA)
		o := ticketexecution.WorkspaceOutcome{
			AttemptID:    att.ID,
			RepositoryID: s.env.repo.ID,
			BranchName:   s.branchName,
			BaseSHA:      s.baseSHA,
			HeadSHA:      headSHA,
			Diff:         diff,
		}
		if o.HeadSHA == "" {
			o.HeadSHA = s.baseSHA
		}

		// Per-workspace dirty-tree warning on a SUCCEEDED IMPLEMENTATION
		// attempt: changes left uncommitted will not ship.
		if att.Status == ticketexecution.StatusSucceeded &&
			purpose != ticket.PurposeInvestigation {
			if dirty, sample := u.workspaceDirtySample(ctx, s.environment); dirty {
				u.log.Log(domainlog.NewWarn("execution succeeded with uncommitted workspace changes",
					domainlog.Fields("job_id", att.JobID, "ticket_id", att.TicketID,
						"workspace", s.env.shortName, "head_sha", o.HeadSHA, "base_sha", o.BaseSHA, "sample", sample)))
				warning := fmt.Sprintf("WARNING [%s]: agent called done with uncommitted changes; these will not ship.\n%s",
					s.env.shortName, sample)
				if strings.TrimSpace(finalMessage) == "" {
					finalMessage = warning
				} else {
					finalMessage = finalMessage + "\n\n" + warning
				}
			}
		}

		// Push per workspace. A push failure on one workspace doesn't
		// stop the others — record the failure in the FinalMessage and
		// leave that outcome's pr_number unset (publish will skip it).
		if att.Status == ticketexecution.StatusSucceeded && o.HasDelta() {
			if !pushedPhase {
				_ = u.broadcast.Publish(ctx, broadcastutil.TicketJobUpdate{
					TicketIDs: []string{cmd.TicketID}, JobID: cmd.JobID, JobKind: string(job.KindExecution), Action: broadcastutil.ActionPushingChanges,
				})
				pushedPhase = true
			}
			if perr := u.pushBranch(ctx, s.environment, s.branchName); perr != nil {
				u.log.Log(domainlog.NewWarn("execution push failed",
					domainlog.Fields("workspace", s.env.shortName, "branch", s.branchName, "err", perr)))
				note := fmt.Sprintf("push failed for %s: %v", s.env.shortName, perr)
				if strings.TrimSpace(finalMessage) == "" {
					finalMessage = note
				} else {
					finalMessage = finalMessage + "\n\n" + note
				}
				// Drop the head SHA so publish does not open a PR for
				// a branch that does not exist on the remote.
				o.HeadSHA = o.BaseSHA
			}
		}

		outcomes = append(outcomes, o)
	}

	routes := make([]WorkspacePublishRoute, 0, len(sessions))
	for _, s := range sessions {
		routes = append(routes, WorkspacePublishRoute{
			RepoKey:        s.env.owner + "/" + s.env.name,
			BaseBranch:     s.env.branch,
			InstallationID: s.env.installationRID,
		})
	}
	return Result{
		JobID:         cmd.JobID,
		Attempt:       att,
		Outcomes:      outcomes,
		PublishRoutes: routes,
		FinalMessage:  finalMessage,
		TicketPurpose: purpose,
	}, nil
}

// bootstrapEnvironments brings up one environment per workspaceEnv in parallel.
// On any failure all successfully-opened sessions are closed and the first
// error is returned with a workspace-prefixed message.
func (u *UseCase) bootstrapEnvironments(ctx context.Context, cmd Command, group output.EnvironmentsGroup, r *resolved,
	branchName string,
) ([]*workspaceSession, error) {
	_ = u.broadcast.Publish(ctx, broadcastutil.TicketJobUpdate{
		TicketIDs: []string{cmd.TicketID}, JobID: cmd.JobID, JobKind: string(job.KindExecution), Action: broadcastutil.ActionBootingWorkspaces,
	})
	type result struct {
		sess *workspaceSession
		err  error
	}

	results := make([]result, len(r.workspaces))
	var wg sync.WaitGroup
	for i, env := range r.workspaces {
		wg.Add(1)
		go func() {
			defer wg.Done()
			sess, err := u.bootstrapOneEnv(ctx, cmd, group, env, branchName)
			results[i] = result{sess: sess, err: err}
		}()
	}
	wg.Wait()

	var firstErr error
	opened := make([]*workspaceSession, 0, len(r.workspaces))
	for _, res := range results {
		if res.sess != nil {
			opened = append(opened, res.sess)
		}
		if res.err != nil && firstErr == nil {
			firstErr = res.err
		}
	}
	if firstErr != nil {
		_ = group.Disconnect()
		return nil, firstErr
	}
	return opened, nil
}

// bootstrapOneEnv starts the environment for a single workspace, clones the repo,
// creates (or checks out from remote) the feature branch, reads the base SHA,
// and runs SETUP if the naokifile declares one. On any failure the session is
// closed before the error is returned.
func (u *UseCase) bootstrapOneEnv(ctx context.Context, cmd Command, group output.EnvironmentsGroup, env workspaceEnv, branchName string) (*workspaceSession, error) {
	repoKey := env.owner + "/" + env.name

	cloneURL, err := env.provider.InstallationCloneURL(ctx, env.owner, env.name)
	if err != nil {
		return nil, fmt.Errorf("%s: mint clone url: %w", repoKey, err)
	}

	envVars := make(map[string]string, len(env.env.EnvValues)+len(env.env.SecretValues))
	maps.Copy(envVars, env.env.EnvValues)
	maps.Copy(envVars, env.env.SecretValues)

	rtLim := env.naoki.Workflows.Runtime.ResolvedLimits()
	wsEnv, err := group.Boot(ctx, env.shortName, output.EnvironmentConfig{
		Image: u.imageRef(env.build.Digest),
		Mounts: []output.Mount{{
			Path:      agentlooptools.WorkspacePath,
			Ephemeral: true,
		}},
		WorkingDir: agentlooptools.WorkspacePath,
		Env:        envVars,
		Resources: output.ResourceLimits{
			CPUCores:      rtLim.CPUCores,
			MemoryBytes:   rtLim.MemoryBytes,
			DiskSizeBytes: u.cfg.DiskSizeBytes,
		},
		NetworkMode: output.NetworkBridge,
		JobID:       cmd.JobID,
		Labels: map[string]string{
			"naoki.job_id":    cmd.JobID,
			"naoki.repo_key":  repoKey,
			"naoki.workspace": env.shortName,
			"naoki.phase":     "execution",
		},
	})
	if err != nil {
		return nil, fmt.Errorf("%s: workspace bootstrap: %w", repoKey, err)
	}
	// Built NAOKIFILE images set WORKDIR under /workspace (e.g. /workspace/repo),
	// leaving the mount non-empty. git clone refuses a non-empty destination.
	if res, err := wsEnv.Exec(ctx,
		[]string{"/bin/sh", "-c", "rm -rf /workspace/* /workspace/.[!.]* /workspace/..?* 2>/dev/null || true"},
		"/",
	); err != nil {
		return nil, fmt.Errorf("%s: clear workspace mount: %w", repoKey, err)
	} else if res.ExitCode != 0 {
		return nil, fmt.Errorf("%s: clear workspace mount exit %d: %s",
			repoKey, res.ExitCode, strings.TrimSpace(res.Stderr))
	}

	cloneRes, err := wsEnv.Exec(ctx,
		[]string{"git", "clone", "--depth=1", "--branch", env.branch, cloneURL, agentlooptools.WorkspacePath},
		"/")
	if err != nil {
		return nil, fmt.Errorf("%s: clone: %w", repoKey, err)
	}
	if cloneRes.ExitCode != 0 {
		return nil, fmt.Errorf("%s: clone exit %d: %s", repoKey, cloneRes.ExitCode, strings.TrimSpace(cloneRes.Stderr))
	}

	if err := u.checkoutBranch(ctx, wsEnv, repoKey, branchName); err != nil {
		return nil, err
	}

	baseSHA, err := u.headSHA(ctx, wsEnv)
	if err != nil {
		return nil, fmt.Errorf("%s: read base sha: %w", repoKey, err)
	}

	if setup, ok := env.naoki.Workflows.Scripts[naokifile.SetupScriptName]; ok {
		setupCtx, cancel := context.WithTimeout(ctx, env.naoki.Workflows.Runtime.ResolvedTimeout())
		stepOut, setupErr := u.shellUC.Execute(setupCtx, posix_shell_steps.Command{
			Environment:  wsEnv,
			WorkingDir:   agentlooptools.WorkspacePath,
			Steps:        setup.Steps,
			Logger:       tracing.LoggerFromContext(ctx, u.log),
			SecretValues: env.env.SecretValues,
			EnvValues:    env.env.EnvValues,
		})
		cancel()
		if setupErr != nil {
			return nil, fmt.Errorf("%s: setup: %w", repoKey, setupErr)
		}
		if stepOut.ExitCode != 0 {
			return nil, fmt.Errorf("%s: setup exit %d: %s", repoKey, stepOut.ExitCode, strings.TrimSpace(stepOut.LastStderr))
		}
	}

	return &workspaceSession{
		env:         env,
		environment: wsEnv,
		branchName:  branchName,
		baseSHA:     baseSHA,
	}, nil
}

// checkoutBranch tries `git checkout -b branchName`. If that fails (non-zero
// exit), the branch likely exists on the remote from a prior aborted attempt;
// we fetch it with --depth=1 and check out from FETCH_HEAD.
func (u *UseCase) checkoutBranch(ctx context.Context, env output.Environment, repoKey, branchName string) error {
	coRes, err := env.Exec(ctx,
		[]string{"git", "-C", agentlooptools.WorkspacePath, "checkout", "-b", branchName},
		agentlooptools.WorkspacePath)
	if err != nil {
		return fmt.Errorf("%s: checkout %s: %w", repoKey, branchName, err)
	}
	if coRes.ExitCode == 0 {
		return nil
	}

	// Branch exists on the remote; fetch the tip and check out from FETCH_HEAD.
	fetchRes, err := env.Exec(ctx,
		[]string{"git", "-C", agentlooptools.WorkspacePath, "fetch", "--depth=1", "origin", branchName},
		agentlooptools.WorkspacePath)
	if err != nil {
		return fmt.Errorf("%s: fetch %s: %w", repoKey, branchName, err)
	}
	if fetchRes.ExitCode != 0 {
		// Fetch also failed: surface the original checkout error.
		return fmt.Errorf("%s: checkout %s exit %d: %s",
			repoKey, branchName, coRes.ExitCode, strings.TrimSpace(coRes.Stderr))
	}

	co2, err := env.Exec(ctx,
		[]string{"git", "-C", agentlooptools.WorkspacePath, "checkout", "-b", branchName, "FETCH_HEAD"},
		agentlooptools.WorkspacePath)
	if err != nil {
		return fmt.Errorf("%s: checkout from FETCH_HEAD: %w", repoKey, err)
	}
	if co2.ExitCode != 0 {
		return fmt.Errorf("%s: checkout from FETCH_HEAD exit %d: %s",
			repoKey, co2.ExitCode, strings.TrimSpace(co2.Stderr))
	}
	return nil
}

// outcomesAtBase produces a no-delta WorkspaceOutcome per session — used
// when the loop fails before capture so the apply step still records
// rows pinning the base SHA per workspace.
func outcomesAtBase(attemptID string, sessions []*workspaceSession, branchName string) []ticketexecution.WorkspaceOutcome {
	out := make([]ticketexecution.WorkspaceOutcome, 0, len(sessions))
	for _, s := range sessions {
		out = append(out, ticketexecution.WorkspaceOutcome{
			AttemptID:    attemptID,
			RepositoryID: s.env.repo.ID,
			BranchName:   branchName,
			BaseSHA:      s.baseSHA,
			HeadSHA:      s.baseSHA,
		})
	}
	return out
}

// workflowNames returns the keys of the naokifile's Workflows.Scripts
// in declaration order, used by the prompt builder's catalog.
func workflowNames(nf naokifile.Naokifile) []string {
	names := make([]string, 0, len(nf.Workflows.Scripts))
	for name := range nf.Workflows.Scripts {
		names = append(names, name)
	}
	return names
}

// workspaceDirtySample reports whether `git status --porcelain` produces
// any output and returns the (possibly trimmed) output for inclusion in
// logs / worklog notes. Errors are swallowed: this is a smell-detector,
// not a precondition.
func (u *UseCase) workspaceDirtySample(ctx context.Context, env output.Environment) (bool, string) {
	res, err := env.Exec(ctx,
		[]string{"git", "-C", agentlooptools.WorkspacePath, "status", "--porcelain"}, agentlooptools.WorkspacePath)
	if err != nil || res.ExitCode != 0 {
		return false, ""
	}
	out := strings.TrimSpace(res.Stdout)
	if out == "" {
		return false, ""
	}
	const cap = 2048
	if len(out) > cap {
		out = out[:cap] + "\n... (truncated)"
	}
	return true, out
}

// The environment's mounted workspace was cloned with an
// installation-token credential URL; reuse that config rather than
// minting a fresh token here.
func (u *UseCase) pushBranch(ctx context.Context, env output.Environment, branch string) error {
	res, err := env.Exec(ctx,
		[]string{"git", "-C", agentlooptools.WorkspacePath, "push", "--set-upstream", "origin", branch},
		agentlooptools.WorkspacePath)
	if err != nil {
		return err
	}
	if res.ExitCode != 0 {
		return fmt.Errorf("git push exit %d: %s", res.ExitCode, strings.TrimSpace(res.Stderr))
	}
	return nil
}

// failAttempt is the terminal-state helper for post-RUNNING failures.
func (u *UseCase) failAttempt(att ticketexecution.Attempt,
	reason ticketexecution.StoppedReason, note string, purpose ticket.Purpose,
	outcomes []ticketexecution.WorkspaceOutcome,
) (Result, error) {
	completedAt := u.now()
	att.Status = ticketexecution.StatusFailed
	att.StoppedReason = reason
	att.CompletedAt = &completedAt
	u.log.Log(domainlog.NewWarn("execution attempt failed post-RUNNING",
		domainlog.Fields("job_id", att.JobID, "ticket_id", att.TicketID, "reason", reason, "note", note)))
	return Result{
		JobID:         att.JobID,
		Attempt:       att,
		Outcomes:      outcomes,
		FinalMessage:  note,
		TicketPurpose: purpose,
	}, nil
}

// captureDiff stages everything and emits a unified diff against
// baseSHA, plus the resulting HEAD SHA. Errors here are swallowed:
// missing diff bytes are not worth failing an otherwise-completed run.
func (u *UseCase) captureDiff(ctx context.Context, env output.Environment, baseSHA string) (diff, headSHA string) {
	_, _ = env.Exec(ctx,
		[]string{"git", "-C", agentlooptools.WorkspacePath, "add", "-A"}, agentlooptools.WorkspacePath)
	res, err := env.Exec(ctx,
		[]string{"git", "-C", agentlooptools.WorkspacePath, "diff", "--staged", baseSHA}, agentlooptools.WorkspacePath)
	if err == nil && res.ExitCode == 0 {
		diff = res.Stdout
	}
	headRes, err := env.Exec(ctx,
		[]string{"git", "-C", agentlooptools.WorkspacePath, "rev-parse", "HEAD"}, agentlooptools.WorkspacePath)
	if err == nil && headRes.ExitCode == 0 {
		headSHA = strings.TrimSpace(headRes.Stdout)
	}
	return diff, headSHA
}

func (u *UseCase) headSHA(ctx context.Context, env output.Environment) (string, error) {
	res, err := env.Exec(ctx,
		[]string{"git", "-C", agentlooptools.WorkspacePath, "rev-parse", "HEAD"}, agentlooptools.WorkspacePath)
	if err != nil {
		return "", err
	}
	if res.ExitCode != 0 {
		return "", fmt.Errorf("rev-parse exit %d: %s", res.ExitCode, strings.TrimSpace(res.Stderr))
	}
	return strings.TrimSpace(res.Stdout), nil
}

// statusForReason maps loop stop reasons to the terminal Status field.
func statusForReason(r ticketexecution.StoppedReason) ticketexecution.Status {
	switch r {
	case ticketexecution.StoppedReasonDone:
		return ticketexecution.StatusSucceeded
	case ticketexecution.StoppedReasonGaveUp,
		ticketexecution.StoppedReasonNeedsClarification,
		ticketexecution.StoppedReasonBlockedExternal,
		ticketexecution.StoppedReasonCriticalProblem:
		return ticketexecution.StatusGaveUp
	case ticketexecution.StoppedReasonCancelled:
		return ticketexecution.StatusAborted
	default:
		return ticketexecution.StatusFailed
	}
}

func splitFullName(full string) (owner, name string, err error) {
	parts := strings.SplitN(full, "/", 2)
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return "", "", fmt.Errorf("invalid full name %q (want owner/name)", full)
	}
	return parts[0], parts[1], nil
}

func sanitizeRepoKey(k string) string { return strings.ReplaceAll(k, "/", "__") }

// imageRef qualifies a raw digest with the configured registry host +
// repo path so the docker daemon can pull it. Falls through to the raw
// value when the host/repo are unset (ECS builder, where the digest
// already names a registry).
func (u *UseCase) imageRef(digest string) string {
	if u.cfg.ImageRefHost == "" || u.cfg.ImageRefRepo == "" {
		return digest
	}
	return u.cfg.ImageRefHost + "/" + u.cfg.ImageRefRepo + "@" + digest
}

// newAttemptID returns a synthetic id for an in-memory ticketexecution
// Attempt. The new world stores this id only inside the JSON payload of
// a tkt_events row, so collision-resistance vs DB uniqueness is the only
// concern — 16 hex bytes is sufficient.
func newAttemptID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		// Fallback to time-based, still unique within a single process tick.
		return fmt.Sprintf("att-%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(b[:])
}

