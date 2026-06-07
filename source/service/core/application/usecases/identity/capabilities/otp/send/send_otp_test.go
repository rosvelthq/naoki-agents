package send_test

import (
	"context"
	"errors"
	"testing"

	"naokiagents/service/core/application/usecases/identity/capabilities/otp/send"
	"naokiagents/service/core/application/usecases/testutil"
)

func TestExecute_SendsOTP(t *testing.T) {
	var emailed string
	auth := &testutil.MockAuthProvider{
		SendEmailOTPFn: func(_ context.Context, email string) error {
			emailed = email
			return nil
		},
	}
	uc := send.NewUseCase(auth)
	_, err := uc.Execute(context.Background(), send.Command{Email: "a@example.com"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if emailed != "a@example.com" {
		t.Fatalf("email = %q", emailed)
	}
}

func TestExecute_AuthError(t *testing.T) {
	auth := &testutil.MockAuthProvider{
		SendEmailOTPFn: func(_ context.Context, _ string) error {
			return errors.New("smtp down")
		},
	}
	uc := send.NewUseCase(auth)
	_, err := uc.Execute(context.Background(), send.Command{Email: "a@example.com"})
	if err == nil {
		t.Fatal("expected error")
	}
}
