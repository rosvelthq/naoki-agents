package run

import (
	agentlooptools "naokiagents/service/core/application/library/tools"
	"strings"

	"context"
	"naokiagents/service/core/application/interfaces"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/application/usecases/workspace/capabilities/naokifile/commit"
	"naokiagents/service/core/ports/output"
	"naokiagents/services/ecosystem"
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

// provisioner is what this use case needs of the Ecosystems service: bring one
// workspace up, run commands and tools in it, tear it down, and say what it
// honours. It is the tools host's Provisioner plus the two verbs this path adds.
type provisioner interface {
	agentlooptools.Provisioner
	Provision(ctx context.Context, spec ecosystem.Spec) (ecosystem.Provisioned, error)
	Destroy(ctx context.Context, ref ecosystem.EcosystemRef) error
}

// UseCase runs a multi-turn agent loop to author and validate a NAOKIFILE.
type UseCase struct {
	ecosystems provisioner
	repos      output.VCSRepositoryRepository
	vcs        output.VCSProviderRegistry
	virtuals   output.NaokifileRepository
	loop       agentloopsvc.AgentLoop
	llm        output.LLMClient
	parser     output.NaokifileParser
	webSearch  output.WebSearchProvider
	webFetch   output.WebFetchProvider
	commit     *commit.UseCase
	cfg        Config
	memory     interfaces.NaokifileMemoryService
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)

func NewUseCase(
	ecosystems provisioner,
	repos output.VCSRepositoryRepository,
	vcs output.VCSProviderRegistry,
	virtuals output.NaokifileRepository,
	loop agentloopsvc.AgentLoop,
	llm output.LLMClient,
	parser output.NaokifileParser,
	webSearch output.WebSearchProvider,
	webFetch output.WebFetchProvider,
	commit *commit.UseCase,
	cfg Config,
) *UseCase {
	return &UseCase{
		ecosystems: ecosystems,
		repos:      repos,
		vcs:        vcs,
		virtuals:   virtuals,
		loop:       loop,
		llm:        llm,
		parser:     parser,
		webSearch:  webSearch,
		webFetch:   webFetch,
		commit:     commit,
		cfg:        cfg.withDefaults(),
	}
}

// WithMemory lets the agent read and write memory. Without it the agent runs as
// it always did.
func (u *UseCase) WithMemory(m interfaces.NaokifileMemoryService) *UseCase {
	u.memory = m
	return u
}
