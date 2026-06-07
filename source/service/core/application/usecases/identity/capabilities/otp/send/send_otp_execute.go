package send

import (
	"context"
	"fmt"
)

func (uc *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if err := uc.auth.SendEmailOTP(ctx, cmd.Email); err != nil {
		return Response{}, fmt.Errorf("send otp: %w", err)
	}
	return Response{}, nil
}
