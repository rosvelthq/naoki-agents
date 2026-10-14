package usecasehttperr

import (
	"errors"
	"log"
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	backlogcommand "naokiagents/service/core/application/errors/backlogcommand"
	billingcommand "naokiagents/service/core/application/errors/billingcommand"
	invitecommand "naokiagents/service/core/application/errors/invitecommand"
	orgcommand "naokiagents/service/core/application/errors/orgcommand"
	publishticket "naokiagents/service/core/application/usecases/tickets/capabilities/publishticket"
	domainenvironment "naokiagents/service/core/domain/environment"
	dominvite "naokiagents/service/core/domain/invite"
	"naokiagents/service/core/domain/llmcredential"
	"naokiagents/service/core/domain/llmmodelpolicy"
	"naokiagents/service/core/domain/llmspendlimit"
	domorganization "naokiagents/service/core/domain/organization"
	domproject "naokiagents/service/core/domain/project"
	"naokiagents/service/core/domain/runtimesettings"
	domticket "naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/ports/output"
)

// WriteUseCaseError maps use-case errors to HTTP responses.
func WriteUseCaseError(w http.ResponseWriter, err error, logPrefix string) {
	if writeInviteTokenError(w, err) ||
		writeValidationError(w, err) ||
		writeNotFoundError(w, err) ||
		writeAuthError(w, err) ||
		WriteBillingLimitError(w, err) ||
		WriteMonthlyLLMLimitError(w, err) {
		return
	}

	switch {
	case errors.Is(err, llmcredential.ErrEncryptionNotConfigured),
		errors.Is(err, llmcredential.ErrVerificationUnavailable):
		httputil.WriteError(w, http.StatusServiceUnavailable, err.Error())
	case errors.Is(err, llmcredential.ErrInvalid):
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, llmcredential.ErrNotFound):
		httputil.WriteError(w, http.StatusNotFound, err.Error())
	case errors.Is(err, llmmodelpolicy.ErrInvalid), errors.Is(err, llmmodelpolicy.ErrDefaultModelUnavailable):
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, runtimesettings.ErrInvalid), errors.Is(err, llmspendlimit.ErrInvalid):
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, llmmodelpolicy.ErrModelNotEnabled):
		httputil.WriteError(w, http.StatusForbidden, err.Error())
	case isBYOKCredentialError(err):
		httputil.WriteError(w, http.StatusBadGateway, err.Error())
	case errors.Is(err, billingcommand.ErrInvalidPlanSelection),
		errors.Is(err, billingcommand.ErrInvalidBillingURL),
		errors.Is(err, billingcommand.ErrOrganizationIDRequired):
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, billingcommand.ErrSubscriptionManagedInPortal),
		errors.Is(err, billingcommand.ErrCustomerNotProvisioned),
		errors.Is(err, domorganization.ErrAlreadyMember),
		errors.Is(err, domorganization.ErrCatalogNameTaken),
		errors.Is(err, publishticket.ErrPullRequestDraft),
		errors.Is(err, publishticket.ErrPullRequestConflict),
		errors.Is(err, publishticket.ErrNoOpenPullRequest),
		errors.Is(err, domproject.ErrNameTaken):
		httputil.WriteError(w, http.StatusConflict, err.Error())
	case errors.Is(err, output.ErrInfrastructure):
		httputil.WriteError(w, http.StatusServiceUnavailable, "service unavailable")
	case errors.Is(err, domainenvironment.ErrBootDisabled):
		httputil.WriteError(w, http.StatusServiceUnavailable, err.Error())
	case errors.Is(err, domorganization.ErrAccountDisabled):
		httputil.WriteError(w, http.StatusForbidden, err.Error())
	default:
		log.Printf("%s: %v", logPrefix, err)
		httputil.WriteError(w, http.StatusInternalServerError, "internal server error")
	}
}

func isBYOKCredentialError(err error) bool {
	var target *output.ErrBYOKCredentialFailed
	return errors.As(err, &target)
}

func writeInviteTokenError(w http.ResponseWriter, err error) bool {
	switch {
	case errors.Is(err, dominvite.ErrNotFound):
		httputil.WriteError(w, http.StatusNotFound, err.Error())
	case errors.Is(err, dominvite.ErrAlreadyUsed):
		httputil.WriteError(w, http.StatusConflict, err.Error())
	case errors.Is(err, dominvite.ErrExpired):
		httputil.WriteError(w, http.StatusGone, err.Error())
	case errors.Is(err, invitecommand.ErrTokenRequired):
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
	default:
		return false
	}
	return true
}

func writeValidationError(w http.ResponseWriter, err error) bool {
	switch {
	case errors.Is(err, backlogcommand.ErrNameRequired),
		errors.Is(err, backlogcommand.ErrDescriptionTooLong),
		errors.Is(err, orgcommand.ErrOrganizationIDRequired),
		errors.Is(err, orgcommand.ErrAccountIDRequired),
		errors.Is(err, orgcommand.ErrNameRequired),
		errors.Is(err, orgcommand.ErrEmailRequired),
		errors.Is(err, orgcommand.ErrMemberIDsRequired),
		errors.Is(err, orgcommand.ErrNamespaceLength),
		errors.Is(err, orgcommand.ErrNamespaceFormat),
		errors.Is(err, orgcommand.ErrUnknownRole),
		errors.Is(err, orgcommand.ErrMemberRoleNotFound),
		errors.Is(err, orgcommand.ErrAgentIDRequired),
		errors.Is(err, orgcommand.ErrSkillIDRequired),
		errors.Is(err, orgcommand.ErrDirectiveIDRequired),
		errors.Is(err, orgcommand.ErrContentRequired),
		errors.Is(err, orgcommand.ErrInvalidAgentStatus),
		errors.Is(err, orgcommand.ErrDirectiveKindRequired),
		errors.Is(err, orgcommand.ErrInvalidDirectiveKind),
		errors.Is(err, domorganization.ErrAgentNotActive),
		errors.Is(err, domticket.ErrAssigneeNotProjectMember),
		errors.Is(err, domticket.ErrPipelineNotAllowed),
		errors.Is(err, domorganization.ErrMustAssignRoleWhenRemovingOwner),
		errors.Is(err, domorganization.ErrCannotRemoveLastOwner),
		errors.Is(err, invitecommand.ErrInviteIDRequired):
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
	default:
		return false
	}
	return true
}

func writeNotFoundError(w http.ResponseWriter, err error) bool {
	switch {
	case errors.Is(err, domorganization.ErrOrganizationNotFound),
		errors.Is(err, domorganization.ErrMemberNotFound),
		errors.Is(err, domorganization.ErrAgentNotFound),
		errors.Is(err, domorganization.ErrSkillNotFound),
		errors.Is(err, domorganization.ErrDirectiveNotFound),
		errors.Is(err, domticket.ErrNotFound):
		httputil.WriteError(w, http.StatusNotFound, err.Error())
	default:
		return false
	}
	return true
}

func writeAuthError(w http.ResponseWriter, err error) bool {
	if errors.Is(err, dominvite.ErrAuthRequired) {
		httputil.WriteError(w, http.StatusUnauthorized, err.Error())
		return true
	}
	return false
}
