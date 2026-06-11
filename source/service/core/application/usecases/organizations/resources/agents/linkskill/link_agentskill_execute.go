package linkskill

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
	if cmd.AgentID == "" {
		return Response{}, fmt.Errorf("%w", orgcommand.ErrAgentIDRequired)
	}
	if cmd.SkillID == "" {
		return Response{}, fmt.Errorf("%w", orgcommand.ErrSkillIDRequired)
	}
	ag, err := u.agents.GetByID(ctx, cmd.OrganizationID, cmd.AgentID)
	if err != nil {
		return Response{}, fmt.Errorf("get agent: %w", err)
	}
	if ag == nil {
		return Response{}, fmt.Errorf("%w", domorganization.ErrAgentNotFound)
	}
	sk, err := u.skills.GetByID(ctx, cmd.OrganizationID, cmd.SkillID)
	if err != nil {
		return Response{}, fmt.Errorf("get skill: %w", err)
	}
	if sk == nil {
		return Response{}, fmt.Errorf("%w", domorganization.ErrSkillNotFound)
	}
	if err := u.agents.LinkSkill(ctx, cmd.OrganizationID, cmd.AgentID, cmd.SkillID); err != nil {
		return Response{}, fmt.Errorf("link skill: %w", err)
	}
	return Response{}, nil
}
