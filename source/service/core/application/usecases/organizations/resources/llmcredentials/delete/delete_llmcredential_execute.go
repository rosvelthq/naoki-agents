package delete

import (
	"context"
	"strings"

	"naokiagents/service/core/domain/llmcredential"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if u.keys == nil {
		return Response{}, llmcredential.ErrEncryptionNotConfigured
	}
	if strings.TrimSpace(cmd.ID) == "" {
		return Response{}, llmcredential.ErrInvalid
	}
	return Response{}, u.repo.Delete(ctx, cmd.OrganizationID, cmd.ID)
}
