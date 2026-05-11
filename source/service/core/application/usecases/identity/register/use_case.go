package register

import (
	"context"
	"fmt"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/usecases/identity/finalize"
	"naokiagents/service/core/domain/auth"
	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	auth     output.AuthProvider
	finalize *finalize.Helper
}

func NewUseCase(
	auth output.AuthProvider,
	tx output.TxManager,
	accts output.AccountRepository,
	orgs output.OrganizationRepository,
) *UseCase {
	return &UseCase{auth: auth, finalize: finalize.New(tx, accts, orgs)}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)

func (h *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	session, err := h.auth.Signup(ctx, auth.Credentials{
		Email:    cmd.Email,
		Password: cmd.Password,
	})
	if err != nil {
		return Response{}, fmt.Errorf("signup: %w", err)
	}

	res, err := h.finalize.Finalize(ctx, session)
	if err != nil {
		return Response{}, err
	}

	return Response{
		AccessToken:  res.AccessToken,
		RefreshToken: res.RefreshToken,
		ExpiresIn:    res.ExpiresIn,
		AccountID:    res.AccountID,
	}, nil
}
