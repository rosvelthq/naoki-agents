package delete

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

// UseCase removes an image: it deletes the metadata row (transactional,
// org-scoped) and then the blob. Metadata is the source of truth, so it
// goes first; a leftover blob after a metadata delete is unreachable
// (no row to sign a URL from) and can be reaped later.
type UseCase struct {
	images output.ImageRepository
	blob   output.BlobStore
	txMgr  output.TxManager
}

func NewUseCase(images output.ImageRepository, blob output.BlobStore, txMgr output.TxManager) *UseCase {
	return &UseCase{images: images, blob: blob, txMgr: txMgr}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
