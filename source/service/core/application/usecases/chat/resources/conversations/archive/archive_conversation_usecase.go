package archive

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	chats output.ChatRepository
}

func NewUseCase(chats output.ChatRepository) *UseCase {
	if chats == nil {
		panic("archive conversation: chat repository is required")
	}
	return &UseCase{chats: chats}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
