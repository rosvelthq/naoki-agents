package config

import "naokiagents/service/presentation/service/internal/bootstrap/env"

type SecretsConfig struct {
	ProjectKey               string
	ProjectKeyID             string
	EnvironmentSessionSecret string
}

func loadSecrets() SecretsConfig {
	return SecretsConfig{
		ProjectKey:               env.GetString("INTERNAL:SECRETS:PROJECT:KEY").Default(""),
		ProjectKeyID:             env.GetString("INTERNAL:SECRETS:PROJECT:KEY_ID").Default("v1"),
		EnvironmentSessionSecret: env.GetString("INTERNAL:ENVIRONMENT:SESSION_SECRET").Default(""),
	}
}
