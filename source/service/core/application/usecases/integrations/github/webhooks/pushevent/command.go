package pushevent

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/vcs"
)

type Command struct {
	interfaces.UseCaseBaseCommand
	Provider       vcs.ProviderKind
	InstallationID string
	// RepositoryRID is the provider-native repo id (GitHub's repository.id).
	// Zero means the webhook payload omitted it; the use case then skips
	// the NAOKIFILE_EVALUATION enqueue path.
	RepositoryRID int64
	RepoFullName  string
	Ref           string // "refs/heads/main"
	HeadSHA       string
	PusherLogin   string
	Forced        bool
	DeliveryID    string
}
