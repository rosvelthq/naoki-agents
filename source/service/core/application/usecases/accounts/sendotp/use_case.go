package sendotp

import (
	"context"
	"fmt"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	auth output.AuthProvider
}

func NewUseCase(auth output.AuthProvider) *UseCase {
	return &UseCase{auth: auth}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)

func (h *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if err := h.auth.SendEmailOTP(ctx, cmd.Email); err != nil {
		return Response{}, fmt.Errorf("send otp: %w", err)
	}
	return Response{}, nil
}
