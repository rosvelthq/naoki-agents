package run

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"naokiagents/service/core/application/interfaces"
	agentlooptools "naokiagents/service/core/application/library/tools"
	fsgrep "naokiagents/service/core/application/library/tools/namespaces/fs/grep"
	fslistdir "naokiagents/service/core/application/library/tools/namespaces/fs/listdir"
	fsreadfile "naokiagents/service/core/application/library/tools/namespaces/fs/readfile"
	shellrun "naokiagents/service/core/application/library/tools/namespaces/shell/run"
	virtualgiveup "naokiagents/service/core/application/library/tools/namespaces/virtual/giveup"
	"naokiagents/service/core/application/library/tools/namespaces/web/webfetch"
	"naokiagents/service/core/application/library/tools/namespaces/web/websearch"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/application/unit"
	agenthelpers "naokiagents/service/core/application/usecases/workspace/capabilities/naokifile/run/library"
	setnaokifiletool "naokiagents/service/core/application/usecases/workspace/capabilities/naokifile/run/library/tools/setnaokifile"
	"naokiagents/service/core/domain/llmusage"
	domainlog "naokiagents/service/core/domain/log"
	"naokiagents/service/core/ports/input"
	"naokiagents/service/core/ports/output"
	"naokiagents/services/ecosystem"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if cmd.RepoID == "" {
		return Response{}, errors.New("naokifileagent: empty repository_id")
	}
	if cmd.JobID == "" {
		return Response{}, errors.New("naokifileagent: empty job_id")
	}
	log := cmd.Log
	if log == nil {
		log = output.Discard
	}

	cl, err := u.openClone(ctx, cmd.RepoID, cmd.JobID, map[string]string{
		"naoki.job_id": cmd.JobID,
		"naoki.phase":  "naokifile_evaluation",
	})
	if err != nil {
		return Response{}, err
	}
	defer cl.destroy()
	owner, repoName, branch, host, wsEnv := cl.owner, cl.name, cl.branch, cl.host, cl.env

	volatile := u.loadVolatileNaokifile(ctx, wsEnv, cmd.RepoID)
	state := agenthelpers.NewLoopState(cmd.RepoID, repoName, log, volatile, u.cfg.MaxSetFailures, u.commit)
	log.Log(domainlog.NewInfo("naokifileagent: volatile loaded",
		domainlog.Fields("has_content", len(volatile) > 0, "content_bytes", len(volatile)),
	))

	mem := u.startMemory(ctx, cmd, log, wsEnv)
	tools := []agentloopsvc.Tool{
		fslistdir.New(host),
		fsreadfile.New(host),
		fsgrep.New(host),
		shellrun.New(host),
		websearch.New(u.webSearch),
		webfetch.New(u.webFetch),
		setnaokifiletool.New(u.parser, state, state),
		virtualgiveup.New(),
	}
	tools = append(tools, mem.tools()...)

	loopRes, err := u.loop.Run(ctx, agentloopsvc.RunInput{
		Conversation: agentloopsvc.Conversation{{
			Role: output.LLMRoleSystem,
			Content: agenthelpers.BuildSystemPrompt(owner+"/"+repoName, branch, repoName, volatile, u.cfg.WorkspaceName) +
				agenthelpers.PriorFailureSection(cmd.PriorFailure) +
				mem.section(ctx),
		}},
		Tools:     tools,
		LLMClient: u.llm,
		Options:   agentloopsvc.RunOptions{MaxIterations: u.cfg.MaxIterations},
		Usage: llmusage.Attribution{
			OrganizationID: input.OrganizationIDFromContext(ctx),
			TurnKind:       llmusage.TurnKindNaokifile,
			PlateKind:      llmusage.PlateJob,
			PlateID:        cmd.JobID,
			JobID:          cmd.JobID,
		},
	})
	if err != nil {
		mem.finish(ctx, interfaces.NaokifileRunInterrupted)
		return Response{}, fmt.Errorf("naokifileagent: loop: %w", err)
	}
	if state.TerminalErr() != nil {
		mem.finish(ctx, interfaces.NaokifileRunInterrupted)
		return Response{}, state.TerminalErr()
	}
	if loopRes.StopReason == agentloopsvc.StopDone && state.BuildNote() != "" {
		u.recordSuccess(ctx, mem, state)
		mem.finish(ctx, interfaces.NaokifileRunSucceeded)
		return Response{Note: state.BuildNote(), Succeeded: true}, nil
	}
	if loopRes.StopReason == agentloopsvc.StopProviderError {
		mem.finish(ctx, interfaces.NaokifileRunInterrupted)
		return Response{}, fmt.Errorf("naokifileagent: provider error: %s", loopRes.FinalMessage)
	}
	log.Log(domainlog.NewWarn("naokifileagent: stopped without success",
		domainlog.Fields("reason", loopRes.StopReason, "iterations", loopRes.IterationCount,
			"set_failures", state.SetFailures()),
	))
	u.recordFailure(ctx, mem, state)
	mem.finish(ctx, interfaces.NaokifileRunFailed)
	return Response{
		Succeeded:   false,
		FailureNote: failureNote(loopRes.StopReason, state.SetFailures(), u.cfg.MaxSetFailures, state.LastFailure()),
	}, nil
}

func failureNote(reason agentloopsvc.StopReason, setFailures, maxSet int, lastFailure string) string {
	var note string
	switch reason {
	case agentloopsvc.StopGaveUp:
		if setFailures >= maxSet {
			note = fmt.Sprintf("agent gave up after %d failed set_naokifile attempts (max %d)", setFailures, maxSet)
		} else {
			note = fmt.Sprintf("agent gave up (%d failed set_naokifile attempts)", setFailures)
		}
	default:
		if setFailures > 0 {
			note = fmt.Sprintf("agent stopped (%s) after %d failed set_naokifile attempts", reason, setFailures)
		} else {
			note = fmt.Sprintf("agent stopped without successful build (%s)", reason)
		}
	}
	if strings.TrimSpace(lastFailure) != "" {
		note += "; last failure: " + strings.TrimSpace(lastFailure)
	}
	return note
}

func (u *UseCase) loadVolatileNaokifile(ctx context.Context, env unit.Executor, repoID string) []byte {
	res, err := env.Exec(ctx, []string{"cat", "/workspace/.naoki/NAOKIFILE"}, "/workspace")
	if err == nil && res.ExitCode == 0 && strings.TrimSpace(res.Stdout) != "" {
		return []byte(res.Stdout)
	}
	v, err := u.virtuals.GetByRepoID(ctx, repoID)
	if err == nil && len(v.Content) > 0 {
		return v.Content
	}
	return nil
}

// runReadOnlyLoop runs a short loop with the profile budget, billed to jobID
// like the NAOKIFILE run, and reports how it ended.
func (u *UseCase) runReadOnlyLoop(ctx context.Context, jobID, prompt string, tools []agentlooptools.Tool) (iterations int, stop string, err error) {
	res, err := u.loop.Run(ctx, agentloopsvc.RunInput{
		Conversation: agentloopsvc.Conversation{{Role: output.LLMRoleSystem, Content: prompt}},
		Tools:        tools,
		LLMClient:    u.llm,
		Options:      agentloopsvc.RunOptions{MaxIterations: ProfileMaxIterations, MaxWallClock: ProfileWallClock},
		Usage: llmusage.Attribution{
			OrganizationID: input.OrganizationIDFromContext(ctx),
			TurnKind:       llmusage.TurnKindNaokifile,
			PlateKind:      llmusage.PlateJob,
			PlateID:        jobID,
			JobID:          jobID,
		},
	})
	return res.IterationCount, string(res.StopReason), err
}

// destroyTimeout bounds one sandbox teardown.
const destroyTimeout = time.Minute

// clone is one sandbox with the repository cloned at /workspace.
type clone struct {
	owner, name, branch string
	host                *agentlooptools.Host
	env                 unit.Executor
	destroy             func()
}

// openClone provisions one workspace unit named after specName and clones the
// repository's default branch into it. labels go on the ecosystem when the
// driver honours labels. On error nothing is left running; on success the
// caller owns destroy.
func (u *UseCase) openClone(ctx context.Context, repoID, specName string, labels map[string]string) (clone, error) {
	repo, err := u.repos.GetByID(ctx, repoID)
	if err != nil {
		return clone{}, fmt.Errorf("naokifileagent: get repo: %w", err)
	}
	if repo == nil {
		return clone{}, fmt.Errorf("%w: repo %s not found", ErrRepositoryInaccessible, repoID)
	}
	provider, err := u.vcs.ForInstallation(ctx, repo.InstallationRID)
	if err != nil {
		return clone{}, fmt.Errorf("naokifileagent: resolve provider: %w", err)
	}
	owner, repoName, err := agenthelpers.SplitRepoFullName(repo.FullName)
	if err != nil {
		return clone{}, err
	}
	cloneURL, err := provider.InstallationCloneURL(ctx, owner, repoName)
	if err != nil {
		return clone{}, fmt.Errorf("naokifileagent: mint clone url: %w", err)
	}
	branch := strings.TrimSpace(repo.DefaultBranch)
	if branch == "" {
		branch = "main"
	}

	if u.ecosystems == nil {
		return clone{}, errors.New("naokifileagent: ecosystems service not configured")
	}

	decl := u.ecosystems.Declaration()
	ws := ecosystem.Unit{
		Name:       u.cfg.WorkspaceName,
		Image:      u.cfg.Image,
		WorkingDir: "/workspace",
		Env:        map[string]string{"GIT_TERMINAL_PROMPT": "0"},
		Mounts:     []ecosystem.Mount{{Path: "/workspace", Ephemeral: true}},
		Net:        ecosystem.NetBridge,
	}
	if !decl.Supports(ecosystem.CapBootCommand) {
		// WorkingDir travels with Command under one capability, and this unit has no
		// Command to begin with — the image keeps itself alive.
		ws.WorkingDir = ""
	}
	if decl.Supports(ecosystem.CapLabels) {
		ws.Labels = map[string]string{
			"naoki.repo_key":  owner + "/" + repoName,
			"naoki.workspace": u.cfg.WorkspaceName,
		}
	}
	spec := ecosystem.Spec{Name: specName, Units: []ecosystem.Unit{ws}}
	if decl.Supports(ecosystem.CapLabels) {
		spec.Labels = labels
	}

	provisioned, err := u.ecosystems.Provision(ctx, spec)
	if err != nil {
		// A ref can come back on a failure nobody could observe, and then it is the
		// only handle to what may still be running.
		if provisioned.Ref != "" {
			_ = u.ecosystems.Destroy(ctx, provisioned.Ref)
		}
		return clone{}, fmt.Errorf("naokifileagent: bootstrap: %w", err)
	}
	// Teardown outlives the caller's deadline: a run stopped by its wall clock
	// must still give its sandbox back.
	destroy := func() {
		dctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), destroyTimeout)
		defer cancel()
		_ = u.ecosystems.Destroy(dctx, provisioned.Ref)
	}
	fail := func(err error) (clone, error) {
		destroy()
		return clone{}, err
	}

	booted, ok := provisioned.Unit(u.cfg.WorkspaceName)
	if !ok {
		return fail(fmt.Errorf("naokifileagent: provisioned ecosystem has no unit %q", u.cfg.WorkspaceName))
	}
	host := agentlooptools.NewHost(u.ecosystems, agentlooptools.Snapshot(provisioned))
	wsEnv, ok := host.ResolveWorkspace(u.cfg.WorkspaceName)
	if !ok {
		return fail(fmt.Errorf("naokifileagent: cannot reach unit %q", booted.Name))
	}
	if err := agenthelpers.EnsureGit(ctx, wsEnv); err != nil {
		return fail(err)
	}
	// Ephemeral /workspace can still have lost+found or image seed; match
	// BootstrapWorkspace and clear before clone into the mount path.
	if res, err := wsEnv.Exec(ctx, []string{"/bin/sh", "-c",
		"rm -rf /workspace/* /workspace/.[!.]* /workspace/..?* 2>/dev/null || true"}, "/"); err != nil {
		return fail(fmt.Errorf("naokifileagent: clear workspace: %w", err))
	} else if res.ExitCode != 0 {
		return fail(fmt.Errorf("naokifileagent: clear workspace exit %d", res.ExitCode))
	}
	cloneRes, err := wsEnv.Exec(ctx, []string{"git", "clone", "--depth=1", "--branch", branch, cloneURL, "/workspace"}, "/")
	if err != nil {
		return fail(fmt.Errorf("naokifileagent: clone exec: %w", err))
	}
	if cloneRes.ExitCode != 0 {
		return fail(fmt.Errorf("%w: clone exit %d: %s",
			ErrRepositoryInaccessible, cloneRes.ExitCode, strings.TrimSpace(cloneRes.Stderr)))
	}
	return clone{owner: owner, name: repoName, branch: branch, host: host, env: wsEnv, destroy: destroy}, nil
}
