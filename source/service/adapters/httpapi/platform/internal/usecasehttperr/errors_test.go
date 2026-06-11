package usecasehttperr_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"naokiagents/service/adapters/httpapi/platform/internal/usecasehttperr"
	backlogcommand "naokiagents/service/core/application/errors/backlogcommand"
	orgcommand "naokiagents/service/core/application/errors/orgcommand"
	dominvite "naokiagents/service/core/domain/invite"
	domorganization "naokiagents/service/core/domain/organization"
)

func TestWriteUseCaseError(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		err        error
		wantStatus int
	}{
		{name: "backlog name required", err: backlogcommand.ErrNameRequired, wantStatus: http.StatusBadRequest},
		{name: "backlog description too long", err: backlogcommand.ErrDescriptionTooLong, wantStatus: http.StatusBadRequest},
		{name: "validation org id", err: orgcommand.ErrOrganizationIDRequired, wantStatus: http.StatusBadRequest},
		{name: "validation email", err: orgcommand.ErrEmailRequired, wantStatus: http.StatusBadRequest},
		{name: "not found org", err: domorganization.ErrOrganizationNotFound, wantStatus: http.StatusNotFound},
		{name: "not found member", err: domorganization.ErrMemberNotFound, wantStatus: http.StatusNotFound},
		{name: "conflict member", err: domorganization.ErrAlreadyMember, wantStatus: http.StatusConflict},
		{name: "forbidden disabled", err: domorganization.ErrAccountDisabled, wantStatus: http.StatusForbidden},
		{name: "invite expired", err: dominvite.ErrExpired, wantStatus: http.StatusGone},
		{name: "invite auth", err: dominvite.ErrAuthRequired, wantStatus: http.StatusUnauthorized},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			rec := httptest.NewRecorder()
			usecasehttperr.WriteUseCaseError(rec, tt.err, "test")
			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d", rec.Code, tt.wantStatus)
			}
		})
	}
}

func TestWriteUseCaseError_WrappedValidation(t *testing.T) {
	t.Parallel()

	rec := httptest.NewRecorder()
	err := fmt.Errorf("%w: admin", orgcommand.ErrUnknownRole)
	usecasehttperr.WriteUseCaseError(rec, err, "test")
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusBadRequest)
	}
}
