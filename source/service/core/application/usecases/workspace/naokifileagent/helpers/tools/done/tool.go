package done

import (
	"context"

	"naokiagents/service/core/application/utilities/tools/definition"
	"naokiagents/service/core/ports/output"
)

const Name = "done"

// Committer runs persist → evaluate → finalize for the current volatile NAOKIFILE.
type Committer interface {
	CommitVolatile(ctx context.Context, repoID string, canonical []byte, log output.Logger) (note string, err error)
}

// LoopState tracks done-tool failures and success.
type LoopState interface {
	Volatile() []byte
	RepoID() string
	Logger() output.Logger
	RecordSuccess(note string)
	RecordTerminal(err error)
	DoneFailures() int
	MaxDoneFailures() int
	IncrementDoneFailures()
}

// Tool validates the volatile NAOKIFILE by building (and smoking when wired).
type Tool struct {
	commit Committer
	st     LoopState
}

func New(commit Committer, st LoopState) *Tool {
	return &Tool{commit: commit, st: st}
}

func (*Tool) Schema() output.ToolSchema {
	return definition.MustOutput(definition.ToolDefinition{
		Name:        Name,
		Description: "Build the image from the current NAOKIFILE. Retry after failures with fixes.",
		Parameters: definition.ToolSchema{
			Type:                 definition.SchemaObject,
			Properties:           map[string]*definition.ToolSchema{},
			AdditionalProperties: definition.Ptr(false),
		},
	})
}
