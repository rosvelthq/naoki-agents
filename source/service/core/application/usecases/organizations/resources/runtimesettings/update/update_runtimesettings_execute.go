package update

import (
	"context"

	"naokiagents/service/core/domain/runtimesettings"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	settings := runtimesettings.Settings{PreviewTTLMinutes: cmd.PreviewTTLMinutes}
	if err := settings.Validate(); err != nil {
		return Response{}, err
	}
	if err := u.repo.Upsert(ctx, cmd.OrganizationID, settings); err != nil {
		return Response{}, err
	}
	return Response{PreviewTTLMinutes: settings.PreviewTTLMinutes}, nil
}
