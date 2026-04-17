package pullrequestreviewevent

import (
	"naokiagents/service/core/application/interfaces"
	"time"

	"naokiagents/service/core/domain/vcs"
)

type Command struct {
	interfaces.UseCaseBaseCommand
	Action         string // "submitted" | "edited" | "dismissed"
	Provider       vcs.ProviderKind
	InstallationID string
	RepoFullName   string
	PRNumber       int
	ReviewState    string // "approved" | "changes_requested" | "commented"
	ReviewBody     string
	ReviewerLogin  string
	SubmittedAt    time.Time
	DeliveryID     string
}
