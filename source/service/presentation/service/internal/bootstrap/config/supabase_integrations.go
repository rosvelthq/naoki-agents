package config

import "naokiagents/service/presentation/service/internal/bootstrap/env"

type SupabaseIntegrationsConfig struct {
	Enabled             bool
	BaseURL             string
	ClientID            string
	ClientSecret        string
	RedirectURL         string
	CallbackRedirectURL string
}

func loadSupabaseIntegrations() SupabaseIntegrationsConfig {
	return SupabaseIntegrationsConfig{
		Enabled:             env.GetBool("EXTERNALS:SUPABASE:INTEGRATIONS:ENABLED").Default(false),
		BaseURL:             env.GetString("EXTERNALS:SUPABASE:INTEGRATIONS:BASE_URL").Default("https://api.supabase.com"),
		ClientID:            env.GetString("EXTERNALS:SUPABASE:INTEGRATIONS:OAUTH:CLIENT_ID").Default(""),
		ClientSecret:        env.GetString("EXTERNALS:SUPABASE:INTEGRATIONS:OAUTH:CLIENT_SECRET").Default(""),
		RedirectURL:         env.GetString("EXTERNALS:SUPABASE:INTEGRATIONS:OAUTH:REDIRECT_URL").Default(""),
		CallbackRedirectURL: env.GetString("EXTERNALS:SUPABASE:INTEGRATIONS:OAUTH:CALLBACK_REDIRECT_URL").Default(""),
	}
}
