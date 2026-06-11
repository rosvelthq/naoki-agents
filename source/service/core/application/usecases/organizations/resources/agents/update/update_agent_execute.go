package update

import (
	"context"
	"fmt"
	"strings"
	"time"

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
	ag, err := u.agents.GetByID(ctx, cmd.OrganizationID, cmd.AgentID)
	if err != nil {
		return Response{}, fmt.Errorf("get agent: %w", err)
	}
	if ag == nil {
		return Response{}, fmt.Errorf("%w", domorganization.ErrAgentNotFound)
	}
	changed := false
	if cmd.Name != nil {
		name := strings.TrimSpace(*cmd.Name)
		if name == "" {
			return Response{}, fmt.Errorf("%w", orgcommand.ErrNameRequired)
		}
		if ag.Name != name {
			ag.Name = name
			changed = true
		}
	}
	if cmd.Description != nil && ag.Description != *cmd.Description {
		ag.Description = *cmd.Description
		changed = true
	}
	if cmd.Status != nil {
		if *cmd.Status != domorganization.AgentStatusActive && *cmd.Status != domorganization.AgentStatusDisabled {
			return Response{}, fmt.Errorf("%w", orgcommand.ErrInvalidAgentStatus)
		}
		if ag.Status != *cmd.Status {
			ag.Status = *cmd.Status
			changed = true
		}
	}
	if changed {
		ag.UpdatedAt = time.Now()
		if err := u.agents.Update(ctx, *ag); err != nil {
			return Response{}, fmt.Errorf("update agent: %w", err)
		}
	}
	return Response{Agent: *ag}, nil
}
