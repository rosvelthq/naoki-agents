package get

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

// UseCase returns the Lab snapshot: draft head when present, otherwise repo blob.
type UseCase struct {
	drafts        interfaces.NaokifileDraftsService
	links         output.VCSRepositoryLinkRepository
	repos         output.VCSRepositoryRepository
	installations output.VCSInstallationRepository
	blobs         output.NaokifileBlobReader // optional; nil skips REPO_BLOB fallback
	// evaluations and parser answer "can this be published?" using the same rule
	// promote enforces. Both nil leaves the snapshot reporting not-promotable.
	evaluations output.NaokifileEvaluationRepository
	parser      output.NaokifileParser
}

func NewUseCase(
	drafts interfaces.NaokifileDraftsService,
	links output.VCSRepositoryLinkRepository,
	repos output.VCSRepositoryRepository,
	installations output.VCSInstallationRepository,
	blobs output.NaokifileBlobReader,
	evaluations output.NaokifileEvaluationRepository,
	parser output.NaokifileParser,
) *UseCase {
	if drafts == nil {
		panic("get naokifile: drafts service is required")
	}
	if links == nil {
		panic("get naokifile: links is required")
	}
	if repos == nil {
		panic("get naokifile: repos is required")
	}
	if installations == nil {
		panic("get naokifile: installations is required")
	}
	return &UseCase{
		drafts:        drafts,
		links:         links,
		repos:         repos,
		installations: installations,
		blobs:         blobs,
		evaluations:   evaluations,
		parser:        parser,
	}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
