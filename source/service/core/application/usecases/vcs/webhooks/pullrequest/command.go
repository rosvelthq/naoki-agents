package pullrequestevent

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/vcs"
)

// Command is the normalized shape of a GitHub `pull_request` webhook payload.
// The handler extracts fields before calling Execute so the use case stays
// provider-agnostic.
type Command struct {
	interfaces.UseCaseBaseCommand
	Action         string // "opened" | "synchronize" | "closed" | "reopened"
	Provider       vcs.ProviderKind
	InstallationID string
	RepoFullName   string
	RepoID         int64
	PRNumber       int
	PRTitle        string
	PRBody         string
	HeadSHA        string
	HeadBranch     string
	BaseBranch     string
	SenderLogin    string
	DeliveryID     string
	// Merged is true when Action == "closed" and the PR was merged (not just closed).
	Merged bool
}
