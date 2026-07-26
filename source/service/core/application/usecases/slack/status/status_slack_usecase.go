package status

import (
	"context"
	"errors"
	"fmt"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

// Command reads the connection status for an organization.
type Command struct {
	interfaces.UseCaseBaseCommand
	OrganizationID string
}

// Response reports whether Slack is connected and, if so, where. The webhook URL
// is never returned.
type Response struct {
	interfaces.UseCaseBaseResponse
	Connected   bool
	TeamName    string
	ChannelName string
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
	integration, err := u.integrations.GetByOrganization(ctx, cmd.OrganizationID)
	if err != nil {
		return Response{}, fmt.Errorf("get slack integration: %w", err)
	}
	if !integration.Connected() {
		return Response{Connected: false}, nil
	}
	return Response{
		Connected:   true,
		TeamName:    integration.TeamName,
		ChannelName: integration.ChannelName,
	}, nil
}
