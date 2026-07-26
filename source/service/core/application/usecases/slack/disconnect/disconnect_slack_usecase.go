package disconnect

import (
	"context"
	"errors"
	"fmt"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

// Command removes an organization's Slack connection.
type Command struct {
	interfaces.UseCaseBaseCommand
	OrganizationID string
}

// Response is empty — disconnect is idempotent.
type Response struct {
	interfaces.UseCaseBaseResponse
}

type UseCase struct {
	integrations output.SlackIntegrationRepository
}

func NewUseCase(integrations output.SlackIntegrationRepository) *UseCase {
	return &UseCase{integrations: integrations}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if cmd.OrganizationID == "" {
		return Response{}, errors.New("organization id is required")
	}
	if err := u.integrations.DeleteByOrganization(ctx, cmd.OrganizationID); err != nil {
		return Response{}, fmt.Errorf("delete slack integration: %w", err)
	}
	return Response{}, nil
}
