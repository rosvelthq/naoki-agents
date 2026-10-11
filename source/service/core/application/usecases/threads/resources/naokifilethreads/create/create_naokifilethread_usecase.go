package create

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	threads output.NaokifileThreadRepository
}

func NewUseCase(threads output.NaokifileThreadRepository) *UseCase {
	if threads == nil {
		panic("create naokifile thread: threads is required")
	}
	return &UseCase{threads: threads}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)

type Command struct {
	interfaces.UseCaseBaseCommand
	OrganizationID string
	ProjectID      string
	RepositoryID   string
	Title          string
	CreatedBy      string
}

type Response struct {
	interfaces.UseCaseBaseResponse
	Thread output.NaokifileThread
}
