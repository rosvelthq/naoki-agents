package config

import (
	"strings"

	"naokiagents/service/presentation/service/internal/bootstrap/env"
)

type RuntimeConfig struct {
	ContainerMode string
	OCI           OCIConfig
}

type OCIConfig struct {
	Registry           string
	AdvertisedRegistry string
	RepositoryPrefix   string
	ImageBuildImpl     string
}

func loadRuntime() RuntimeConfig {
	return RuntimeConfig{
		ContainerMode: strings.TrimSpace(strings.ToLower(env.GetString("NAOKI_CONTAINER_RUNTIME").Default(""))),
		OCI:           loadOCI(),
	}
}

func loadOCI() OCIConfig {
	return OCIConfig{
		Registry:           strings.TrimSpace(env.GetString("NAOKI_OCI_REGISTRY").Default("")),
		AdvertisedRegistry: strings.TrimSpace(env.GetString("NAOKI_OCI_ADVERTISED_HOST").Default("")),
		RepositoryPrefix:   strings.TrimSpace(env.GetString("NAOKI_OCI_REPOSITORY_PREFIX").Default("")),
		ImageBuildImpl:     strings.TrimSpace(strings.ToLower(env.GetString("NAOKI_IMAGE_BUILD_IMPL").Default(""))),
	}
}
