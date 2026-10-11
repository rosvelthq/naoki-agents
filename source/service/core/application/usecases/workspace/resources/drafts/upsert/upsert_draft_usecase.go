package upsert

import "naokiagents/service/core/application/interfaces"

type UseCase struct{ drafts interfaces.NaokifileDraftsService }

func NewUseCase(drafts interfaces.NaokifileDraftsService) *UseCase {
	if drafts == nil { panic("upsert draft: drafts service is required") }
	return &UseCase{drafts: drafts}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
