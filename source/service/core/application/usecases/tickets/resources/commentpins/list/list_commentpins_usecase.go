package list

import (
	"naokiagents/service/core/application/interfaces"

	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	tickets output.CommentPinRepository
}

func NewUseCase(tickets output.CommentPinRepository) *UseCase {
	if tickets == nil {
		panic("list_commentpins: comment pin repository is required")
	}
	return &UseCase{tickets: tickets}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
