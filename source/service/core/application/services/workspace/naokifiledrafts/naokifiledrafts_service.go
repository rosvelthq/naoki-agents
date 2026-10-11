// Package naokifiledrafts manages immutable NAOKIFILE revisions and their head.
package naokifiledrafts

import (
	"errors"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

var (
	ErrInvalidRequest = errors.New("naokifiledrafts: invalid request")
)

type service struct {
	parser    output.NaokifileParser
	revisions output.NaokifileRevisionRepository
	heads     output.NaokifileHeadRepository
}

var _ interfaces.NaokifileDraftsService = (*service)(nil)

func NewService(
	parser output.NaokifileParser,
	revisions output.NaokifileRevisionRepository,
	heads output.NaokifileHeadRepository,
) interfaces.NaokifileDraftsService {
	if parser == nil {
		panic("naokifiledrafts: parser is required")
	}
	if revisions == nil {
		panic("naokifiledrafts: revision repository is required")
	}
	if heads == nil {
		panic("naokifiledrafts: head repository is required")
	}
	return &service{parser: parser, revisions: revisions, heads: heads}
}
