package get

import "context"

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	settings, err := u.repo.Get(ctx, cmd.OrganizationID)
	if err != nil {
		return Response{}, err
	}
	return Response{PreviewTTLMinutes: settings.PreviewTTLMinutes}, nil
}
