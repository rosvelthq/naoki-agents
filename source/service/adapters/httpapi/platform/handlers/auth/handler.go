package auth

import (
	signin "naokiagents/service/core/application/usecases/identity/capabilities/authentication/signin"
	signup "naokiagents/service/core/application/usecases/identity/capabilities/authentication/signup"
	sendotp "naokiagents/service/core/application/usecases/identity/capabilities/otp/send"
	verifyotp "naokiagents/service/core/application/usecases/identity/capabilities/otp/verify"
	listorganizations "naokiagents/service/core/application/usecases/organizations/resources/organizations/list"
	"naokiagents/service/core/ports/output"
)

// Handler exposes HTTP handlers for authentication endpoints.
type Handler struct {
	auth              output.AuthProvider
	signup            *signup.UseCase
	signin            *signin.UseCase
	listOrganizations *listorganizations.UseCase
	sendOTP           *sendotp.UseCase
	verifyOTP         *verifyotp.UseCase
}

// NewHandler creates an auth handler backed by the given provider.
func NewHandler(
	auth output.AuthProvider,
	signup *signup.UseCase,
	signin *signin.UseCase,
	listOrganizations *listorganizations.UseCase,
	sendOTP *sendotp.UseCase,
	verifyOTP *verifyotp.UseCase,
) *Handler {
	return &Handler{
		auth:              auth,
		signup:            signup,
		signin:            signin,
		listOrganizations: listOrganizations,
		sendOTP:           sendOTP,
		verifyOTP:         verifyOTP,
	}
}
