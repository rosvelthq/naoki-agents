package create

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
	name := strings.TrimSpace(cmd.Name)
	if name == "" {
		return Response{}, fmt.Errorf("%w", orgcommand.ErrNameRequired)
	}
	status := cmd.Status
	if status == "" {
		status = domorganization.AgentStatusActive
	}
	if status != domorganization.AgentStatusActive && status != domorganization.AgentStatusDisabled {
		return Response{}, fmt.Errorf("%w", orgcommand.ErrInvalidAgentStatus)
	}
	now := time.Now()
	ag := domorganization.Agent{
		OrganizationID: cmd.OrganizationID,
		Name:           name, Description: strings.TrimSpace(cmd.Description),
		Status: status, CreatedAt: now, UpdatedAt: now,
	}
	id, err := u.agents.Create(ctx, ag)
	if err != nil {
		return Response{}, fmt.Errorf("create agent: %w", err)
	}
	ag.ID = id
	return Response{Agent: ag}, nil
}
