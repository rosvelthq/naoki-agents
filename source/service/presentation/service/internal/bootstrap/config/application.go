package config

import (
	"strings"
	"time"

	"naokiagents/service/presentation/service/internal/bootstrap/env"
)

type ApplicationConfig struct {
	Port                           string
	BaseURL                        string
	EnvironmentDomain                  string
	EnvironmentSecureCookies           bool
	EnvironmentTTL                     time.Duration
	TLSCert                        string
	TLSKey                         string
	OrganizationInvitationCallback string
	SupabaseURL                    string
	PublishableKey                 string
	SecretKey                      string
	DatabaseURL                    string
}

func loadApplication() ApplicationConfig {
	baseURL := env.GetString("PRESENTATION_BASE_URL").Default("http://127.0.0.1:8080")
	secureCookies := env.GetBool("NAOKI_ENVIRONMENT_SECURE_COOKIES").Default(strings.HasPrefix(strings.ToLower(strings.TrimSpace(baseURL)), "https://"))
	return ApplicationConfig{
		Port:                           env.NormalizeTCPListenAddr(env.GetString("PRESENTATION_PORT").Default(":8080")),
		BaseURL:                        baseURL,
		EnvironmentDomain:                  env.GetString("NAOKI_ENVIRONMENT_DOMAIN").Default("localhost"),
		EnvironmentSecureCookies:           secureCookies,
		EnvironmentTTL:                     time.Duration(env.GetInt("NAOKI_ENVIRONMENT_TTL_HOURS").Default(24)) * time.Hour,
		TLSCert:                        env.GetString("PRESENTATION_TLS_CERT").Default(""),
		TLSKey:                         env.GetString("PRESENTATION_TLS_KEY").Default(""),
		OrganizationInvitationCallback: env.GetString("ORGANIZATION_INVITATION_CALLBACK").Default("http://localhost:5173/invites?token="),
		SupabaseURL:                    env.GetString("SUPABASE_URL").Default("http://127.0.0.1:54321"),
		PublishableKey:                 env.GetString("SUPABASE_PUBLISHABLE_KEY").Default(""),
		SecretKey:                      env.GetString("SUPABASE_SECRET_KEY").Default(""),
		DatabaseURL:                    env.GetString("DATABASE_URL").Default("postgresql://postgres:postgres@127.0.0.1:54322/postgres"),
	}
}
