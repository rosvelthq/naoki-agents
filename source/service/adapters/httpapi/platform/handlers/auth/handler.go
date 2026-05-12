package auth

import (
	listorganizations "naokiagents/service/core/application/usecases/organizations/list"
	loginaccount "naokiagents/service/core/application/usecases/identity/login"
	registeraccount "naokiagents/service/core/application/usecases/identity/register"
	sendotp "naokiagents/service/core/application/usecases/identity/sendotp"
	verifyotp "naokiagents/service/core/application/usecases/identity/verifyotp"
	"naokiagents/service/core/ports/output"
)

// Handler exposes HTTP handlers for authentication endpoints.
type Handler struct {
	auth              output.AuthProvider
	orgs              output.OrganizationRepository
	register          *registeraccount.UseCase
	login             *loginaccount.UseCase
	listOrganizations *listorganizations.UseCase
	sendOTP           *sendotp.UseCase
	verifyOTP         *verifyotp.UseCase
}

// NewHandler creates an auth handler backed by the given provider.
func NewHandler(
	auth output.AuthProvider,
	orgs output.OrganizationRepository,
	register *registeraccount.UseCase,
	login *loginaccount.UseCase,
	listOrganizations *listorganizations.UseCase,
	sendOTP *sendotp.UseCase,
	verifyOTP *verifyotp.UseCase,
) *Handler {
	return &Handler{
		auth:              auth,
		orgs:              orgs,
		register:          register,
		login:             login,
		listOrganizations: listOrganizations,
		sendOTP:           sendOTP,
		verifyOTP:         verifyOTP,
	}
}
