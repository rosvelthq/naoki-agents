package list

import (
	"context"

	"naokiagents/service/core/domain/llmcredential"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if u.keys == nil {
		return Response{}, llmcredential.ErrEncryptionNotConfigured
	}
	rows, err := u.repo.List(ctx, cmd.OrganizationID)
	if err != nil {
		return Response{}, err
	}
	views := make([]llmcredential.View, len(rows))
	for i := range rows {
		views[i] = rows[i].View()
	}
	return Response{Credentials: views}, nil
}
