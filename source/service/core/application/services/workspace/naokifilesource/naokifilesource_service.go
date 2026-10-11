// Package naokifilesource resolves explicitly pinned NAOKIFILE sources.
package naokifilesource

import (
	"errors"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

var (
	ErrInvalidSource = errors.New("naokifilesource: invalid pinned source")
	ErrSourceChanged = errors.New("naokifilesource: repository blob no longer matches pin")
)

type service struct {
	repos     output.VCSRepositoryRepository
	blobs     output.NaokifileBlobReader
	revisions output.NaokifileRevisionRepository
}

var _ interfaces.NaokifileSourceService = (*service)(nil)

func NewService(
	repos output.VCSRepositoryRepository,
	blobs output.NaokifileBlobReader,
	revisions output.NaokifileRevisionRepository,
) interfaces.NaokifileSourceService {
	if repos == nil {
		panic("naokifilesource: repository repository is required")
	}
	if blobs == nil {
		panic("naokifilesource: blob reader is required")
	}
	if revisions == nil {
		panic("naokifilesource: revision repository is required")
	}
	return &service{repos: repos, blobs: blobs, revisions: revisions}
}
