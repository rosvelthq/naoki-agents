package internal

import (
	"naokiagents/service/core/application/usecases/workspace/helpers"
	"naokiagents/service/core/domain/naokifile"
)

// NormalizeDraft repairs common LLM mistakes before validation.
func NormalizeDraft(nf naokifile.Naokifile, repoShortName string) naokifile.Naokifile {
	return helpers.NormalizeDraft(nf, repoShortName)
}
