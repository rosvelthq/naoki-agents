package config

import "naokiagents/service/presentation/service/internal/bootstrap/env"

type SecretsConfig struct {
	ProjectKey            string
	ProjectKeyID          string
	EnvironmentSessionSecret  string
}

func loadSecrets() SecretsConfig {
	return SecretsConfig{
		ProjectKey:           env.GetString("NAOKI_PROJECT_SECRETS_KEY").Default(""),
		ProjectKeyID:         env.GetString("NAOKI_PROJECT_SECRETS_KEY_ID").Default("v1"),
		EnvironmentSessionSecret: env.GetString("NAOKI_ENVIRONMENT_SESSION_SECRET").Default(""),
	}
}
