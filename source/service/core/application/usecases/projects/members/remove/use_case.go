package removeprojectmember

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
	if cmd.ProjectID == "" || cmd.AccountID == "" {
		return Response{}, fmt.Errorf("project id and account id are required")
	}
	if err := uc.prjMembers.Remove(ctx, cmd.ProjectID, cmd.AccountID); err != nil {
		return Response{}, fmt.Errorf("remove project member: %w", err)
	}
	return Response{}, nil
}
