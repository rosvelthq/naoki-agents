package pushevent

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/vcs"
)

type Command struct {
	interfaces.UseCaseBaseCommand
	Provider       vcs.ProviderKind
	InstallationID string
	RepoFullName   string
	Ref            string // "refs/heads/main"
	HeadSHA        string
	PusherLogin    string
	Forced         bool
	DeliveryID     string
}
