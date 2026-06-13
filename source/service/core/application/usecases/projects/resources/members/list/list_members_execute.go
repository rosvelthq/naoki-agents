package list

import (
	"context"
	"fmt"
)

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
