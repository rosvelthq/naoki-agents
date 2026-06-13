// Package mergereview is the dispatch target for GitHub
// `pull_request_review` webhook events. No-op placeholder — IP-195 and
// IP-198 will fill in the business logic.
package mergereview

import (
	"naokiagents/service/core/application/interfaces"
)

type UseCase struct{}

func NewUseCase() *UseCase { return &UseCase{} }

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
