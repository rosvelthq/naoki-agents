package usecasehttperr_test

import (
	"encoding/json"
	"fmt"
	domproject "naokiagents/service/core/domain/project"
	"net/http"
	"net/http/httptest"
	"testing"

	"naokiagents/service/adapters/httpapi/platform/internal/usecasehttperr"
	backlogcommand "naokiagents/service/core/application/errors/backlogcommand"
	orgcommand "naokiagents/service/core/application/errors/orgcommand"
	publishticket "naokiagents/service/core/application/usecases/tickets/capabilities/publishticket"
	"naokiagents/service/core/domain/billing"
	dominvite "naokiagents/service/core/domain/invite"
	"naokiagents/service/core/domain/llmmodelpolicy"
	"naokiagents/service/core/domain/organization"
	"naokiagents/service/core/domain/ticket"
)

func TestWriteUseCaseError_MapsCatalogAndTicketErrors(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		err  error
		code int
	}{
		{name: "agent not found", err: organization.ErrAgentNotFound, code: http.StatusNotFound},
		{name: "agent inactive", err: organization.ErrAgentNotActive, code: http.StatusBadRequest},
		{name: "catalog duplicate", err: organization.ErrCatalogNameTaken, code: http.StatusConflict},
		{name: "ticket missing", err: ticket.ErrNotFound, code: http.StatusNotFound},
		{name: "backlog name required", err: backlogcommand.ErrNameRequired, code: http.StatusBadRequest},
		{name: "backlog description too long", err: backlogcommand.ErrDescriptionTooLong, code: http.StatusBadRequest},
		{name: "validation org id", err: orgcommand.ErrOrganizationIDRequired, code: http.StatusBadRequest},
		{name: "validation email", err: orgcommand.ErrEmailRequired, code: http.StatusBadRequest},
		{name: "not found org", err: organization.ErrOrganizationNotFound, code: http.StatusNotFound},
		{name: "not found member", err: organization.ErrMemberNotFound, code: http.StatusNotFound},
		{name: "conflict member", err: organization.ErrAlreadyMember, code: http.StatusConflict},
		{name: "forbidden disabled", err: organization.ErrAccountDisabled, code: http.StatusForbidden},
		{name: "invite expired", err: dominvite.ErrExpired, code: http.StatusGone},
		{name: "invite auth", err: dominvite.ErrAuthRequired, code: http.StatusUnauthorized},
		{name: "plan limit", err: billing.LimitReached(billing.FeatureProjects, 1, 1), code: http.StatusPaymentRequired},
	}
	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			rec := httptest.NewRecorder()
			usecasehttperr.WriteUseCaseError(rec, tc.err, "test")
			if rec.Code != tc.code {
				t.Fatalf("status = %d, want %d", rec.Code, tc.code)
			}
		})
	}
}

func TestWriteUseCaseError_WrappedTicketNotFound(t *testing.T) {
	t.Parallel()

	rec := httptest.NewRecorder()
	usecasehttperr.WriteUseCaseError(rec, fmt.Errorf("%w: ticket-1", ticket.ErrNotFound), "test")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusNotFound)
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

func TestWriteUseCaseError_DefaultModelWithoutKey(t *testing.T) {
	rec := httptest.NewRecorder()
	err := &llmmodelpolicy.DefaultModelUnavailableError{Model: "anthropic/claude-haiku-4-5"}
	usecasehttperr.WriteUseCaseError(rec, err, "test")
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
	var body struct {
		Error string `json:"error"`
	}
	if decodeErr := json.NewDecoder(rec.Body).Decode(&body); decodeErr != nil {
		t.Fatal(decodeErr)
	}
	if body.Error != "anthropic/claude-haiku-4-5 has no key on this workspace. Add one in Settings → LLM keys or pick another default." {
		t.Fatalf("body = %#v", body)
	}
}

func TestWriteUseCaseError_MapsPublishConflicts(t *testing.T) {
	t.Parallel()

	cases := []error{
		publishticket.ErrPullRequestDraft,
		fmt.Errorf("pull request acme/repo#7: %w", publishticket.ErrPullRequestConflict),
		fmt.Errorf("ticket t-1: %w", publishticket.ErrNoOpenPullRequest),
	}
	for _, err := range cases {
		rec := httptest.NewRecorder()
		usecasehttperr.WriteUseCaseError(rec, err, "test")
		if rec.Code != http.StatusConflict {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusConflict)
		}
		var body struct {
			Error string `json:"error"`
		}
		if decodeErr := json.NewDecoder(rec.Body).Decode(&body); decodeErr != nil {
			t.Fatal(decodeErr)
		}
		if body.Error != err.Error() {
			t.Fatalf("error = %q, want %q", body.Error, err)
		}
	}
}

func TestWriteUseCaseError_BillingLimitBody(t *testing.T) {
	t.Parallel()

	rec := httptest.NewRecorder()
	err := fmt.Errorf("wrap: %w", billing.LimitReached(billing.FeatureProjects, 1, 1))
	usecasehttperr.WriteUseCaseError(rec, err, "test")
	if rec.Code != http.StatusPaymentRequired {
		t.Fatalf("status = %d, want 402", rec.Code)
	}
	var body usecasehttperr.BillingLimitResponse
	if decodeErr := json.NewDecoder(rec.Body).Decode(&body); decodeErr != nil {
		t.Fatal(decodeErr)
	}
	if body.Error != "plan limit reached" || body.Code != "plan_limit_reached" {
		t.Fatalf("body = %+v", body)
	}
	if body.Feature != billing.FeatureProjects || body.Limit != 1 || body.Current != 1 {
		t.Fatalf("body = %+v", body)
	}
}

func TestWriteUseCaseError_DuplicateProjectNameIsAConflict(t *testing.T) {
	t.Parallel()

	rec := httptest.NewRecorder()
	usecasehttperr.WriteUseCaseError(rec, fmt.Errorf("create project: %w", domproject.ErrNameTaken), "test")
	if rec.Code != http.StatusConflict {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusConflict)
	}
}
