package config

import "naokiagents/service/presentation/service/internal/bootstrap/env"

type HostedVCSConfig struct {
	Provider     string
	Installation string
}

func loadHostedVCS() HostedVCSConfig {
	return HostedVCSConfig{
		Provider:     env.GetString("EXTERNALS:HOSTED:VCS:PROVIDER").Default(""),
		Installation: env.GetString("EXTERNALS:HOSTED:VCS:INSTALLATION").Default(""),
	}
}
