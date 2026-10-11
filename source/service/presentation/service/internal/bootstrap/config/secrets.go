package config

import "naokiagents/service/presentation/service/internal/bootstrap/env"

type SecretsConfig struct {
	ProjectKey               string
	ProjectKeyID             string
	EnvironmentSessionSecret string

	// Per-organization data keys (envelope encryption). KMSKeyID (alias, id or
	// ARN) selects AWS KMS; otherwise LocalMasterKey (base64 of 32 bytes) wraps
	// them locally. With neither, features that need them are off.
	KMSKeyID       string
	KMSRegion      string
	LocalMasterKey string
}

func loadSecrets() SecretsConfig {
	return SecretsConfig{
		ProjectKey:               env.GetString("INTERNAL:SECRETS:PROJECT:KEY").Default(""),
		ProjectKeyID:             env.GetString("INTERNAL:SECRETS:PROJECT:KEY_ID").Default("v1"),
		EnvironmentSessionSecret: env.GetString("INTERNAL:ENVIRONMENT:SESSION_SECRET").Default(""),
		KMSKeyID:                 env.GetString("INTERNAL:SECRETS:KMS:KEY_ID").Default(""),
		KMSRegion:                env.GetString("INTERNAL:SECRETS:KMS:REGION").Default("us-east-1"),
		LocalMasterKey:           env.GetString("INTERNAL:SECRETS:LOCAL_MASTER_KEY").Default(""),
	}
}
