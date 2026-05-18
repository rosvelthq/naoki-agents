package config

import "naokiagents/service/presentation/service/internal/bootstrap/env"

type HostedVCSConfig struct {
	Provider     string
	Installation string
}

func loadHostedVCS() HostedVCSConfig {
	return HostedVCSConfig{
		Provider:     env.GetString("HOSTED_VCS_PROVIDER").Default(""),
		Installation: env.GetString("HOSTED_VCS_INSTALLATION").Default(""),
	}
}
