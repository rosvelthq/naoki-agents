package setnaokifile

import (
	"context"

	"naokiagents/service/core/application/library/tools/definition"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/ports/output"
)

const Name = "set_naokifile"

// Committer runs persist → evaluate → finalize (build, verify, publish, smoke).
type Committer interface {
	Execute(ctx context.Context, repoID string, canonical []byte, log output.Logger) (note string, err error)
}

// LoopState tracks set_naokifile failures and terminal success.
type LoopState interface {
	RepoID() string
	RepoShortName() string
	Logger() output.Logger
	RecordSuccess(note string)
	RecordTerminal(err error)
	RecordFailure(summary string)
	SetFailures() int
	MaxSetFailures() int
	IncrementSetFailures()
}

// Tool validates a proposed NAOKIFILE end-to-end.
type Tool struct {
	parser output.NaokifileParser
	commit Committer
	st     LoopState
}

func New(parser output.NaokifileParser, commit Committer, st LoopState) *Tool {
	return &Tool{parser: parser, commit: commit, st: st}
}

var _ agentloopsvc.Tool = (*Tool)(nil)

func (t *Tool) Schema() output.ToolSchema {
	return definition.MustOutput(definition.ToolDefinition{
		Name: Name,
		Description: "Submit a complete NAOKIFILE (YAML), persist it, build and verify the image, " +
			"run project smoke (SETUP, then RUN must listen on 0.0.0.0 at the first IMAGE.PORTS port), and publish. " +
			"Returns SUCCESS only when the full pipeline passes. " +
			"On failure, read status/phase/message and revise the NAOKIFILE before calling again.",
		Parameters: definition.ToolSchema{
			Type: definition.SchemaObject,
			Properties: map[string]*definition.ToolSchema{
				"naokifile_yaml": {
					Type:        definition.SchemaString,
					Description: "Full NAOKIFILE document as YAML (COMPILER, TAG, IMAGE, WORKFLOWS).",
				},
			},
			Required:             []string{"naokifile_yaml"},
			AdditionalProperties: definition.Ptr(false),
		},
	})
}
