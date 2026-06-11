package delete

import (
	"context"
	"fmt"
	orgcommand "naokiagents/service/core/application/errors/orgcommand"
	domorganization "naokiagents/service/core/domain/organization"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if cmd.OrganizationID == "" {
		return Response{}, fmt.Errorf("%w", orgcommand.ErrOrganizationIDRequired)
	}
	if cmd.SkillID == "" {
		return Response{}, fmt.Errorf("%w", orgcommand.ErrSkillIDRequired)
	}
	sk, err := u.skills.GetByID(ctx, cmd.OrganizationID, cmd.SkillID)
	if err != nil {
		return Response{}, fmt.Errorf("get skill: %w", err)
	}
	if sk == nil {
		return Response{}, fmt.Errorf("%w", domorganization.ErrSkillNotFound)
	}
	if err := u.skills.Delete(ctx, cmd.OrganizationID, cmd.SkillID); err != nil {
		return Response{}, fmt.Errorf("delete skill: %w", err)
	}
	return Response{}, nil
}
