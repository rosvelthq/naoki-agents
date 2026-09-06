package run

import (
	"context"
	"errors"
	"fmt"
	"strings"

	agentlooptools "naokiagents/service/core/application/library/tools"
	fsgrep "naokiagents/service/core/application/library/tools/namespaces/fs/grep"
	fslistdir "naokiagents/service/core/application/library/tools/namespaces/fs/listdir"
	fsreadfile "naokiagents/service/core/application/library/tools/namespaces/fs/readfile"
	shellrun "naokiagents/service/core/application/library/tools/namespaces/shell/run"
	virtualgiveup "naokiagents/service/core/application/library/tools/namespaces/virtual/giveup"
	"naokiagents/service/core/application/library/tools/namespaces/web/webfetch"
	"naokiagents/service/core/application/library/tools/namespaces/web/websearch"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	agenthelpers "naokiagents/service/core/application/usecases/workspace/capabilities/naokifile/run/library"
	setnaokifiletool "naokiagents/service/core/application/usecases/workspace/capabilities/naokifile/run/library/tools/setnaokifile"
	"naokiagents/service/core/domain/llmusage"
	domainlog "naokiagents/service/core/domain/log"
	"naokiagents/service/core/ports/input"
	"naokiagents/service/core/ports/output"
	"naokiagents/service/core/ports/output/pod"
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

	repo, err := u.repos.GetByID(ctx, cmd.RepoID)
	if err != nil {
		return Response{}, fmt.Errorf("naokifileagent: get repo: %w", err)
	}
	if repo == nil {
		return Response{}, fmt.Errorf("%w: repo %s not found", ErrRepositoryInaccessible, cmd.RepoID)
	}
	provider, err := u.vcs.ForInstallation(ctx, repo.InstallationRID)
	if err != nil {
		return Response{}, fmt.Errorf("naokifileagent: resolve provider: %w", err)
	}
	owner, repoName, err := agenthelpers.SplitRepoFullName(repo.FullName)
	if err != nil {
		return Response{}, err
	}
	cloneURL, err := provider.InstallationCloneURL(ctx, owner, repoName)
	if err != nil {
		return Response{}, fmt.Errorf("naokifileagent: mint clone url: %w", err)
	}
	branch := strings.TrimSpace(repo.DefaultBranch)
	if branch == "" {
		branch = "main"
	}

	if u.envProvider == nil {
		return Response{}, errors.New("naokifileagent: environments provider not configured")
	}
	group := u.envProvider.NewEcosystem("")
	defer func() { _ = group.Disconnect() }()

	wsEnv, err := group.Boot(ctx, u.cfg.WorkspaceName, pod.Spec{
		Image:       u.cfg.Image,
		Mounts:      []pod.Mount{{Path: "/workspace", Ephemeral: true}},
		WorkingDir:  "/workspace",
		Variables:         map[string]string{"GIT_TERMINAL_PROMPT": "0"},
		NetMode: pod.NetBridge,
		EcosystemID: pod.EcosystemID(cmd.JobID),
		Labels: map[string]string{
			"naoki.job_id":    cmd.JobID,
			"naoki.repo_key":  owner + "/" + repoName,
			"naoki.workspace": u.cfg.WorkspaceName,
			"naoki.phase":     "naokifile_evaluation",
		},
	})
	if err != nil {
		return Response{}, fmt.Errorf("naokifileagent: bootstrap: %w", err)
	}
	if err := agenthelpers.EnsureGit(ctx, wsEnv); err != nil {
		return Response{}, err
	}
	// Ephemeral /workspace can still have lost+found or image seed; match
	// BootstrapWorkspace and clear before clone into the mount path.
	if res, err := wsEnv.Exec(ctx, []string{"/bin/sh", "-c",
		"rm -rf /workspace/* /workspace/.[!.]* /workspace/..?* 2>/dev/null || true"}, "/"); err != nil {
		return Response{}, fmt.Errorf("naokifileagent: clear workspace: %w", err)
	} else if res.ExitCode != 0 {
		return Response{}, fmt.Errorf("naokifileagent: clear workspace exit %d", res.ExitCode)
	}
	cloneRes, err := wsEnv.Exec(ctx, []string{"git", "clone", "--depth=1", "--branch", branch, cloneURL, "/workspace"}, "/")
	if err != nil {
		return Response{}, fmt.Errorf("naokifileagent: clone exec: %w", err)
	}
	if cloneRes.ExitCode != 0 {
		return Response{}, fmt.Errorf("%w: clone exit %d: %s",
			ErrRepositoryInaccessible, cloneRes.ExitCode, strings.TrimSpace(cloneRes.Stderr))
	}

	volatile := u.loadVolatileNaokifile(ctx, wsEnv, cmd.RepoID)
	state := agenthelpers.NewLoopState(cmd.RepoID, repoName, log, volatile, u.cfg.MaxSetFailures, u.commit)
	log.Log(domainlog.NewInfo("naokifileagent: volatile loaded",
		domainlog.Fields("has_content", len(volatile) > 0, "content_bytes", len(volatile)),
	))

	host := agentlooptools.NewHost(group)
	loopRes, err := u.loop.Run(ctx, agentloopsvc.RunInput{
		Conversation: agentloopsvc.Conversation{{
			Role:    output.LLMRoleSystem,
			Content: agenthelpers.BuildSystemPrompt(owner+"/"+repoName, branch, repoName, volatile, u.cfg.WorkspaceName),
		}},
		Tools: []agentloopsvc.Tool{
			fslistdir.New(host),
			fsreadfile.New(host),
			fsgrep.New(host),
			shellrun.New(host),
			websearch.New(u.webSearch),
			webfetch.New(u.webFetch),
			setnaokifiletool.New(u.parser, state, state),
			virtualgiveup.New(),
		},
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
		return Response{}, fmt.Errorf("naokifileagent: loop: %w", err)
	}
	if state.TerminalErr() != nil {
		return Response{}, state.TerminalErr()
	}
	if loopRes.StopReason == agentloopsvc.StopDone && state.BuildNote() != "" {
		return Response{Note: state.BuildNote(), Succeeded: true}, nil
	}
	if loopRes.StopReason == agentloopsvc.StopProviderError {
		return Response{}, fmt.Errorf("naokifileagent: provider error: %s", loopRes.FinalMessage)
	}
	log.Log(domainlog.NewWarn("naokifileagent: stopped without success",
		domainlog.Fields("reason", loopRes.StopReason, "iterations", loopRes.IterationCount,
			"set_failures", state.SetFailures()),
	))
	return Response{
		Succeeded:   false,
		FailureNote: failureNote(loopRes.StopReason, state.SetFailures(), u.cfg.MaxSetFailures),
	}, nil
}

func failureNote(reason agentloopsvc.StopReason, setFailures, maxSet int) string {
	switch reason {
	case agentloopsvc.StopGaveUp:
		if setFailures >= maxSet {
			return fmt.Sprintf("agent gave up after %d failed set_naokifile attempts (max %d)", setFailures, maxSet)
		}
		return fmt.Sprintf("agent gave up (%d failed set_naokifile attempts)", setFailures)
	default:
		if setFailures > 0 {
			return fmt.Sprintf("agent stopped (%s) after %d failed set_naokifile attempts", reason, setFailures)
		}
		return fmt.Sprintf("agent stopped without successful build (%s)", reason)
	}
}

func (u *UseCase) loadVolatileNaokifile(ctx context.Context, env pod.Pod, repoID string) []byte {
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
