package upload

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/input"
	"naokiagents/service/core/ports/output"
)

// UseCase uploads one image: it validates the request against the
// per-owner domain constraints, persists metadata org-scoped, and writes
// the bytes to the BlobStore under an org-prefixed key.
type UseCase struct {
	blob   output.BlobStore
	images output.ImageRepository
	org    input.CurrentOrganization
	txMgr  output.TxManager
	bucket string
}

func NewUseCase(
	blob output.BlobStore,
	images output.ImageRepository,
	org input.CurrentOrganization,
	txMgr output.TxManager,
	bucket string,
) *UseCase {
	return &UseCase{blob: blob, images: images, org: org, txMgr: txMgr, bucket: bucket}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
