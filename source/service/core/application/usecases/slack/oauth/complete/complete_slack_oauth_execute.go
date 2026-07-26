package complete

import (
	"context"
	"errors"
	"fmt"

	"naokiagents/service/core/domain/slack"
)

// Execute validates `state`, exchanges `code` for a channel-bound incoming
// webhook, and upserts the organization's Slack integration. The authenticated
// caller must match the user the state was issued to — otherwise an intercepted
// state could bind a Slack workspace to someone else's organization.
func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if cmd.Code == "" {
		return Response{}, errors.New("code is required")
	}
	if cmd.State == "" {
		return Response{}, errors.New("state is required")
	}
	if cmd.AuthenticatedUserID == "" {
		return Response{}, errors.New("authenticated user is required")
	}

	payload, err := u.signer.Verify(ctx, cmd.State)
	if err != nil {
		return Response{}, fmt.Errorf("verify oauth state: %w", err)
	}
	if payload.UserID != cmd.AuthenticatedUserID {
		return Response{}, errors.New("state does not match authenticated user")
	}
	if payload.OrganizationID == "" {
		return Response{}, errors.New("state is missing organization")
	}

	result, err := u.client.ExchangeCode(ctx, cmd.Code)
	if err != nil {
		return Response{}, fmt.Errorf("exchange oauth code: %w", err)
	}

	if _, err := u.integrations.Upsert(ctx, slack.Integration{
		OrganizationID: payload.OrganizationID,
		TeamID:         result.TeamID,
		TeamName:       result.TeamName,
		ChannelID:      result.ChannelID,
		ChannelName:    result.ChannelName,
		WebhookURL:     result.WebhookURL,
		ConfiguredBy:   payload.UserID,
	}); err != nil {
		return Response{}, fmt.Errorf("persist slack integration: %w", err)
	}

	return Response{
		OrganizationID: payload.OrganizationID,
		TeamName:       result.TeamName,
		ChannelName:    result.ChannelName,
	}, nil
}
