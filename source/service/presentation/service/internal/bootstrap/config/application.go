package config

import (
	"naokiagents/service/presentation/service/internal/bootstrap/env"
)

type ApplicationConfig struct {
	Port                           string
	BaseURL                        string
	OrganizationInvitationCallback string
	SupabaseURL                    string
	PublishableKey                 string
	SecretKey                      string
	DatabaseURL                    string
}

func loadApplication() ApplicationConfig {
	return ApplicationConfig{
		Port:                           env.NormalizeTCPListenAddr(env.GetString("PRESENTATION_PORT").Default(":8080")),
		BaseURL:                        env.GetString("PRESENTATION_BASE_URL").Default("http://127.0.0.1:8080"),
		OrganizationInvitationCallback: env.GetString("ORGANIZATION_INVITATION_CALLBACK").Default("http://localhost:5173/invites?token="),
		SupabaseURL:                    env.GetString("SUPABASE_URL").Default("http://127.0.0.1:54321"),
		PublishableKey:                 env.GetString("SUPABASE_PUBLISHABLE_KEY").Default(""),
		SecretKey:                      env.GetString("SUPABASE_SECRET_KEY").Default(""),
		DatabaseURL:                    env.GetString("DATABASE_URL").Default("postgresql://postgres:postgres@127.0.0.1:54322/postgres"),
	}
}
