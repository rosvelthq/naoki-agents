package upload

import (
	"io"

	"naokiagents/service/core/application/interfaces"
)

type Command struct {
	interfaces.UseCaseBaseCommand
	ActorAccountID string
	ThreadID       string
	ContentType    string
	Size           int64
	Content        io.Reader
}
