package list

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	threads output.NaokifileThreadRepository
}

func NewUseCase(threads output.NaokifileThreadRepository) *UseCase {
	if threads == nil {
		panic("list naokifile threads: threads is required")
	}
	return &UseCase{threads: threads}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)

type Command struct {
	interfaces.UseCaseBaseCommand
	OrganizationID string
	ProjectID      string
	RepositoryID   string
}

type Response struct {
	interfaces.UseCaseBaseResponse
	Threads []output.NaokifileThread
}
