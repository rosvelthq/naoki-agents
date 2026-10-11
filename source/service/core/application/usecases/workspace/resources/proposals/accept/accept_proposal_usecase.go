package accept

import "naokiagents/service/core/application/interfaces"

type UseCase struct {
	drafts interfaces.NaokifileDraftsService
}

func NewUseCase(d interfaces.NaokifileDraftsService) *UseCase {
	if d == nil {
		panic("accept proposal: drafts service is required")
	}
	return &UseCase{d}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
