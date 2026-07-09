//go:build integration

package integration

import (
	"os"
	"testing"
)

func authSignupEnabled() bool {
	return os.Getenv("INTERNAL__AUTH__SIGNUP_ENABLED") == "true"
}

func authPasswordLoginEnabled() bool {
	return os.Getenv("INTERNAL__AUTH__PASSWORD_LOGIN_ENABLED") == "true"
}

// SkipIfPasswordAuthRoutesDisabled skips tests that depend on POST /v1/auth/signup
// or POST /v1/auth/login when those routes are not registered.
func SkipIfPasswordAuthRoutesDisabled(t *testing.T) {
	t.Helper()
	if authSignupEnabled() || authPasswordLoginEnabled() {
		return
	}
	t.Skip("password auth HTTP routes disabled; set INTERNAL__AUTH__SIGNUP_ENABLED and/or INTERNAL__AUTH__PASSWORD_LOGIN_ENABLED")
}

// SkipIfSignupRouteDisabled skips tests that require POST /v1/auth/signup.
func SkipIfSignupRouteDisabled(t *testing.T) {
	t.Helper()
	if authSignupEnabled() {
		return
	}
	t.Skip("signup route disabled; set INTERNAL__AUTH__SIGNUP_ENABLED=true")
}

// SkipIfPasswordLoginRouteDisabled skips tests that require POST /v1/auth/login.
func SkipIfPasswordLoginRouteDisabled(t *testing.T) {
	t.Helper()
	if authPasswordLoginEnabled() {
		return
	}
	t.Skip("password login route disabled; set INTERNAL__AUTH__PASSWORD_LOGIN_ENABLED=true")
}
