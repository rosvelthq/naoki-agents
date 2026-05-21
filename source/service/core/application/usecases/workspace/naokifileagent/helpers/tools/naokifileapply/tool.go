package naokifileapply

import (
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/ports/output"
)

const Name = "naokifile_apply"

// Volatile holds in-loop NAOKIFILE bytes until done persists them.
type Volatile interface {
	SetCanonical([]byte)
}

// Tool applies a full NAOKIFILE JSON document into volatile storage.
type Tool struct {
	parser output.NaokifileParser
	store  Volatile
}

func New(parser output.NaokifileParser, store Volatile) *Tool {
	return &Tool{parser: parser, store: store}
}

var _ agentloopsvc.Tool = (*Tool)(nil)
