package pullrequestreviewcommentevent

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
	PRNumber       int
	CommentID      int64
	CommentBody    string
	InReplyToID    int64 // 0 if top-level
	CommenterLogin string
	CreatedAt      time.Time
	DeliveryID     string
}
