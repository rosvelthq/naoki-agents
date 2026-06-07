package authhttperr_test

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"naokiagents/service/adapters/httpapi/platform/internal/authhttperr"
	authsession "naokiagents/service/core/application/errors/authsession"
	"naokiagents/service/core/ports/output"
)

func TestWriteSendOTPError(t *testing.T) {
	t.Parallel()

	rec := httptest.NewRecorder()
	authhttperr.WriteSendOTPError(rec, output.ErrOTPRateLimited, "send otp")
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusTooManyRequests)
	}

	rec = httptest.NewRecorder()
	authhttperr.WriteSendOTPError(rec, errors.New("smtp down"), "send otp")
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusInternalServerError)
	}
}

func TestWriteSigninError(t *testing.T) {
	t.Parallel()

	rec := httptest.NewRecorder()
	authhttperr.WriteSigninError(rec, fmt.Errorf("%w: %w", authsession.ErrInvalidCredentials, errors.New("bad")), "signin")
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusUnauthorized)
	}

	rec = httptest.NewRecorder()
	authhttperr.WriteSigninError(rec, fmt.Errorf("%w: %w", authsession.ErrProvisionFailed, errors.New("db")), "signin")
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusInternalServerError)
	}
}

func TestWriteSignupError(t *testing.T) {
	t.Parallel()

	rec := httptest.NewRecorder()
	authhttperr.WriteSignupError(rec, fmt.Errorf("%w: %w", authsession.ErrInvalidCredentials, errors.New("taken")), "signup")
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusBadRequest)
	}
}

func TestWriteVerifyOTPError(t *testing.T) {
	t.Parallel()

	rec := httptest.NewRecorder()
	authhttperr.WriteVerifyOTPError(rec, output.ErrOTPInvalid, "verify otp")
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusUnauthorized)
	}

	rec = httptest.NewRecorder()
	authhttperr.WriteVerifyOTPError(rec, output.ErrOTPRateLimited, "verify otp")
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusTooManyRequests)
	}
}
