package remove

import (
	"context"
	"fmt"
)

func (uc *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if cmd.ProjectID == "" || cmd.AccountID == "" {
		return Response{}, fmt.Errorf("project id and account id are required")
	}
	if err := uc.prjMembers.Remove(ctx, cmd.ProjectID, cmd.AccountID); err != nil {
		return Response{}, fmt.Errorf("remove project member: %w", err)
	}
	return Response{}, nil
}
