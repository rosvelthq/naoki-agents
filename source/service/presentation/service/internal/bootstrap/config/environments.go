package config

import (
	"strings"

	"naokiagents/service/presentation/service/internal/bootstrap/env"
)

// EnvironmentsConfig wires isolated execution environments (Docker, mock, …).
type EnvironmentsConfig struct {
	ProviderMode string
	OCI          OCIConfig
}

type OCIConfig struct {
	Registry           string
	AdvertisedRegistry string
	RepositoryPrefix   string
	ImageBuildImpl     string
}

func loadEnvironments() EnvironmentsConfig {
	return EnvironmentsConfig{
		ProviderMode: strings.TrimSpace(strings.ToLower(env.GetString("INTERNAL:ENVIRONMENT:PROVIDER").Default(""))),
		OCI:          loadOCI(),
	}
}

func loadOCI() OCIConfig {
	return OCIConfig{
		Registry:           strings.TrimSpace(env.GetString("INTERNAL:OCI:REGISTRY").Default("")),
		AdvertisedRegistry: strings.TrimSpace(env.GetString("INTERNAL:OCI:ADVERTISED_HOST").Default("")),
		RepositoryPrefix:   strings.TrimSpace(env.GetString("INTERNAL:OCI:REPOSITORY_PREFIX").Default("")),
		ImageBuildImpl:     strings.TrimSpace(strings.ToLower(env.GetString("INTERNAL:OCI:IMAGE_BUILD_IMPL").Default(""))),
	}
}
