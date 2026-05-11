package issuecommentevent

import (
	"naokiagents/service/core/application/interfaces"
	"time"

	"naokiagents/service/core/domain/vcs"
)

type Command struct {
	interfaces.UseCaseBaseCommand
	Action         string // "created" | "edited" | "deleted"
	Provider       vcs.ProviderKind
	InstallationID string
	RepoFullName   string
	IssueNumber    int
	CommentID      int64
	CommentBody    string
	CommenterLogin string
	CreatedAt      time.Time
	DeliveryID     string
}
