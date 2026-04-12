package auth

import (
	loginaccount "naokiagents/service/core/application/usecases/accounts/login"
	registeraccount "naokiagents/service/core/application/usecases/accounts/register"
	"naokiagents/service/core/ports/output"
)

// Handler exposes HTTP handlers for authentication endpoints.
type Handler struct {
	auth     output.AuthProvider
	register *registeraccount.UseCase
	login    *loginaccount.UseCase
}

// NewHandler creates an auth handler backed by the given provider.
func NewHandler(auth output.AuthProvider, register *registeraccount.UseCase, login *loginaccount.UseCase) *Handler {
	return &Handler{auth: auth, register: register, login: login}
}
