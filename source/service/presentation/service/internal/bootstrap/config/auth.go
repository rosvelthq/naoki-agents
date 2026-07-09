package config

import (
	"naokiagents/service/presentation/service/internal/bootstrap/env"
)

// AuthConfig gates optional password auth HTTP routes. OTP routes are always registered.
type AuthConfig struct {
	SignupEnabled        bool
	PasswordLoginEnabled bool
}

func loadAuth() AuthConfig {
	return AuthConfig{
		SignupEnabled:        env.GetBool("INTERNAL:AUTH:SIGNUP_ENABLED").Default(false),
		PasswordLoginEnabled: env.GetBool("INTERNAL:AUTH:PASSWORD_LOGIN_ENABLED").Default(false),
	}
}
