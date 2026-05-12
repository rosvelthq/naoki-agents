package listprojectmembers

import (
	"context"
	"fmt"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	prjMembers output.ProjectMemberRepository
}

func NewUseCase(prjMembers output.ProjectMemberRepository) *UseCase {
	return &UseCase{prjMembers: prjMembers}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)

func (uc *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if cmd.ProjectID == "" {
		return Response{}, fmt.Errorf("project id is required")
	}
	members, err := uc.prjMembers.List(ctx, cmd.ProjectID)
	if err != nil {
		return Response{}, fmt.Errorf("list project members: %w", err)
	}
	return Response{Members: members}, nil
}
