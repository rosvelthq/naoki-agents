package config

import (
	"strings"
	"time"

	"naokiagents/service/presentation/service/internal/bootstrap/env"
)

type ApplicationConfig struct {
	Port                           string
	BaseURL                        string
	EnvironmentDomain              string
	EnvironmentSecureCookies       bool
	EnvironmentTTL                   time.Duration
	TLSCert                        string
	TLSKey                         string
	OrganizationInvitationCallback string
	SupabaseURL                    string
	PublishableKey                 string
	SecretKey                      string
	DatabaseURL                    string
}

func loadApplication() ApplicationConfig {
	baseURL := env.GetString("PRESENTATION:API:BASE_URL").Default("http://127.0.0.1:8080")
	secureCookies := env.GetBool("INTERNAL:ENVIRONMENT:SECURE_COOKIES").Default(strings.HasPrefix(strings.ToLower(strings.TrimSpace(baseURL)), "https://"))
	return ApplicationConfig{
		Port:                           env.NormalizeTCPListenAddr(env.GetString("PRESENTATION:API:PORT").Default(":8080")),
		BaseURL:                        baseURL,
		EnvironmentDomain:              env.GetString("INTERNAL:ENVIRONMENT:DOMAIN").Default("localhost"),
		EnvironmentSecureCookies:       secureCookies,
		EnvironmentTTL:                 time.Duration(env.GetInt("INTERNAL:ENVIRONMENT:TTL_HOURS").Default(24)) * time.Hour,
		TLSCert:                        env.GetString("PRESENTATION:API:TLS:CERT").Default(""),
		TLSKey:                         env.GetString("PRESENTATION:API:TLS:KEY").Default(""),
		OrganizationInvitationCallback: env.GetString("PRESENTATION:ORGANIZATION:INVITATION_CALLBACK").Default("http://localhost:5173/invites?token="),
		SupabaseURL:                    env.GetString("EXTERNALS:SUPABASE:URL").Default("http://127.0.0.1:54321"),
		PublishableKey:                 env.GetString("EXTERNALS:SUPABASE:PUBLISHABLE_KEY").Default(""),
		SecretKey:                      env.GetString("EXTERNALS:SUPABASE:SECRET_KEY").Default(""),
		DatabaseURL:                    env.GetString("INTERNAL:DATABASE_URLS:PRIMARY").Default("postgresql://postgres:postgres@127.0.0.1:54322/postgres"),
	}
}
