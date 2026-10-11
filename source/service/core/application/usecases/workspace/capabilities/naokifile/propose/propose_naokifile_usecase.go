package propose

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

// curatedFiles lists the files the snapshot includes by default. Order
// matters: the first hits are the most useful signal for the LLM.
var curatedFiles = []string{
	".naoki/NAOKIFILE",
	"Dockerfile",
	".env.example",
	".env.sample",
	".env.template",
	".env.dist",
	"env.example",
	"docker-compose.yml",
	"docker-compose.yaml",
	"compose.yml",
	"compose.yaml",
	"package.json",
	"pyproject.toml",
	"requirements.txt",
	"go.mod",
	"Cargo.toml",
	"build.gradle",
	"build.gradle.kts",
	"pom.xml",
	"Gemfile",
	"composer.json",
	"Makefile",
	"README.md",
	"README",
}

// snapshotByteCap bounds the total bytes pulled into the prompt. Small
// by design: the model context window is the budget and we want to fail
// fast on monorepos rather than truncate silently.
const snapshotByteCap = 64 * 1024

// MaxDraftBytes is the upper bound on the YAML body extracted from an
// LLM response. It is generous; production NAOKIFILEs are well under 4 KB.
const MaxDraftBytes = 32 * 1024

// snapshot is the bounded view of the repository the prompt sees.
type snapshot struct {
	fullName      string
	defaultBranch string
	topLevel      []snapshotEntry
	files         []snapshotFile
}

type snapshotEntry struct {
	path string
	kind string // "blob" | "tree"
}

type snapshotFile struct {
	path    string
	content string
}

// UseCase drafts a NAOKIFILE via a single LLM completion. It is
// deliberately one-shot: multi-turn tool-use is the fallback if v1
// quality is insufficient (see plan §"Out of scope").
type UseCase struct {
	repos     output.VCSRepositoryRepository
	registry  output.VCSProviderRegistry
	llm       output.LLMClient
	completer interfaces.MeteredCompleter
	parser    output.NaokifileParser
	model     string
	logger    output.Logger
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)

// NewUseCase wires the drafter. model is the LLM identifier; empty
// selects the adapter default. parser is used to canonicalize drafts
// (parse → validate → re-marshal) so what lands in virtual_naokifiles is
// trusted by construction.
func NewUseCase(
	repos output.VCSRepositoryRepository,
	registry output.VCSProviderRegistry,
	llm output.LLMClient,
	completer interfaces.MeteredCompleter,
	parser output.NaokifileParser,
	model string,
	log output.Logger,
) *UseCase {
	if log == nil {
		log = output.Discard
	}
	return &UseCase{repos: repos, registry: registry, llm: llm, completer: completer, parser: parser, model: model, logger: log}
}

func (u *UseCase) log(cmd *Command) output.Logger {
	if cmd != nil && cmd.Log != nil {
		return cmd.Log
	}
	return u.logger
}
