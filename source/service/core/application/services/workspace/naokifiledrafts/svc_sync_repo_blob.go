package naokifiledrafts

import (
	"context"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/naokifile"
)

func (s *service) SyncRepoBlob(ctx context.Context, request interfaces.NaokifileSyncRepoBlobRequest) (interfaces.NaokifileSnapshot, error) {
	return s.save(ctx, interfaces.NaokifileSaveDraftRequest{
		Scope:               request.Scope,
		Content:             request.Content,
		ExpectedHeadVersion: request.ExpectedHeadVersion,
		BaseBranch:          request.Branch,
		BaseCommitSHA:       request.CommitSHA,
		AuthorKind:          naokifile.AuthorKindSystem,
		AuthorID:            "repo-blob-sync",
	}, naokifile.SourceKindRepoBlob)
}
