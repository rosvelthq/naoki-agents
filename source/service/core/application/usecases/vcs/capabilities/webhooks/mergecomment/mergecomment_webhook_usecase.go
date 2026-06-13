// Package mergecomment is the dispatch target for GitHub
// `pull_request_review_comment` webhook events. No-op placeholder — IP-195
// and IP-196 will fill in the business logic.
package mergecomment

import (
	"naokiagents/service/core/application/interfaces"
)

type UseCase struct{}

func NewUseCase() *UseCase { return &UseCase{} }

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
