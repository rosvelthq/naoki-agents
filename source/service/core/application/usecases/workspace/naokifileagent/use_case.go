package naokifileagent

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"naokiagents/service/core/application/interfaces"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/application/usecases/workspace/commit_volatile_naokifile"
	agenthelpers "naokiagents/service/core/application/usecases/workspace/naokifileagent/helpers"
	setnaokifiletool "naokiagents/service/core/application/usecases/workspace/naokifileagent/helpers/tools/setnaokifile"
	agentlooptools "naokiagents/service/core/application/utilities/tools"
	fsgrep "naokiagents/service/core/application/utilities/tools/namespaces/fs/grep"
	fslistdir "naokiagents/service/core/application/utilities/tools/namespaces/fs/listdir"
	fsreadfile "naokiagents/service/core/application/utilities/tools/namespaces/fs/readfile"
	shellrun "naokiagents/service/core/application/utilities/tools/namespaces/shell/run"
	virtualgiveup "naokiagents/service/core/application/utilities/tools/namespaces/virtual/giveup"
	"naokiagents/service/core/application/utilities/tools/namespaces/web/webfetch"
	"naokiagents/service/core/application/utilities/tools/namespaces/web/websearch"
	domainlog "naokiagents/service/core/domain/log"
	"naokiagents/service/core/ports/output"
)

const (
	DefaultImage          = "docker.io/library/alpine:3.20"
	DefaultWorkspace      = "repo"
	DefaultIterFactor     = 10
	DefaultMaxSetFailures = 10
)

// Config tunes the agent loop.
type Config struct {
	Image          string
	WorkspaceName  string
	MaxSetFailures int
	MaxIterations  int
}

func (c Config) withDefaults() Config {
	if strings.TrimSpace(c.Image) == "" {
		c.Image = DefaultImage
	}
	if strings.TrimSpace(c.WorkspaceName) == "" {
		c.WorkspaceName = DefaultWorkspace
	}
	if c.MaxSetFailures <= 0 {
		c.MaxSetFailures = DefaultMaxSetFailures
	}
	if c.MaxIterations <= 0 {
		c.MaxIterations = c.MaxSetFailures * DefaultIterFactor
	}
	return c
}

// UseCase runs a multi-turn agent loop to author and validate a NAOKIFILE.
type UseCase struct {
	envProvider output.EnvironmentsProvider
	repos       output.VCSRepositoryRepository
	vcs         output.VCSProviderRegistry
	virtuals    output.NaokifileRepository
	loop        agentloopsvc.AgentLoop
	llm         output.LLMClient
	parser      output.NaokifileParser
	webSearch   output.WebSearchProvider
	webFetch    output.WebFetchProvider
	commit      *commit_volatile_naokifile.UseCase
	cfg         Config
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)

func NewUseCase(
	envProvider output.EnvironmentsProvider,
	repos output.VCSRepositoryRepository,
	vcs output.VCSProviderRegistry,
	virtuals output.NaokifileRepository,
	loop agentloopsvc.AgentLoop,
	llm output.LLMClient,
	parser output.NaokifileParser,
	webSearch output.WebSearchProvider,
	webFetch output.WebFetchProvider,
	commit *commit_volatile_naokifile.UseCase,
	cfg Config,
) *UseCase {
	return &UseCase{
		envProvider: envProvider,
		repos:       repos,
		vcs:         vcs,
		virtuals:    virtuals,
		loop:        loop,
		llm:         llm,
		parser:      parser,
		webSearch:   webSearch,
		webFetch:    webFetch,
		commit:      commit,
		cfg:         cfg.withDefaults(),
	}
}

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
	group := u.envProvider.NewGroup()
	defer func() { _ = group.Disconnect() }()

	wsEnv, err := group.Boot(ctx, u.cfg.WorkspaceName, output.EnvironmentConfig{
		Image:       u.cfg.Image,
		Mounts:      []output.Mount{{Path: "/workspace", Ephemeral: true}},
		WorkingDir:  "/workspace",
		Env:         map[string]string{"GIT_TERMINAL_PROMPT": "0"},
		NetworkMode: output.NetworkBridge,
		JobID:       cmd.JobID,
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

func (u *UseCase) loadVolatileNaokifile(ctx context.Context, env output.Environment, repoID string) []byte {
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
