package config

import (
	"fmt"
	"strings"
	"time"

	"naokiagents/service/presentation/service/internal/bootstrap/env"
)

// EnvironmentsConfig wires isolated execution environments (Docker, mock, …).
type EnvironmentsConfig struct {
	ProviderMode string
	OCI          OCIConfig
	AWSLambda    AWSLambdaConfig
	MicroVM      MicroVMConfig
}

type MicroVMConfig struct {
	NodeURL          string
	RequestTimeout   time.Duration
	PollInterval     time.Duration
	ProvisionTimeout time.Duration
	DeleteTimeout    time.Duration
	TTLMinutes       int
}

type AWSLambdaConfig struct {
	Endpoint          string
	ExecutionEndpoint string
	APIKey            string
	RequestTimeout    time.Duration
	PollInterval      time.Duration
	ProvisionTimeout  time.Duration
	DeleteTimeout     time.Duration
	DefaultPort       int
	TTLMinutes        int
}

type OCIConfig struct {
	Registry               string
	AdvertisedRegistry     string
	PushRegistry           string
	RepositoryPrefix       string
	ImageBuildImpl         string
	CodeBuildProject       string
	CodeBuildRegion        string
	CodeBuildRepositoryURL string
}

func loadEnvironments() (EnvironmentsConfig, error) {
	requestTimeout, err := environmentDuration(
		"INTERNAL:ENVIRONMENT:AWS_LAMBDA:REQUEST_TIMEOUT",
		"15s",
	)
	if err != nil {
		return EnvironmentsConfig{}, err
	}
	pollInterval, err := environmentDuration(
		"INTERNAL:ENVIRONMENT:AWS_LAMBDA:POLL_INTERVAL",
		"2s",
	)
	if err != nil {
		return EnvironmentsConfig{}, err
	}
	provisionTimeout, err := environmentDuration(
		"INTERNAL:ENVIRONMENT:AWS_LAMBDA:PROVISION_TIMEOUT",
		"3m",
	)
	if err != nil {
		return EnvironmentsConfig{}, err
	}
	deleteTimeout, err := environmentDuration(
		"INTERNAL:ENVIRONMENT:AWS_LAMBDA:DELETE_TIMEOUT",
		"3m",
	)
	if err != nil {
		return EnvironmentsConfig{}, err
	}
	defaultPort, err := env.GetInt(
		"INTERNAL:ENVIRONMENT:AWS_LAMBDA:DEFAULT_PORT",
	).PositiveDefault(8022)
	if err != nil {
		return EnvironmentsConfig{}, err
	}
	ttlMinutes, err := env.GetInt(
		"INTERNAL:ENVIRONMENT:AWS_LAMBDA:TTL_MINUTES",
	).PositiveDefault(120)
	if err != nil {
		return EnvironmentsConfig{}, err
	}

	microvmRequestTimeout, err := environmentDuration(
		"INTERNAL:ENVIRONMENT:MICROVM:REQUEST_TIMEOUT",
		"15s",
	)
	if err != nil {
		return EnvironmentsConfig{}, err
	}
	microvmPollInterval, err := environmentDuration(
		"INTERNAL:ENVIRONMENT:MICROVM:POLL_INTERVAL",
		"2s",
	)
	if err != nil {
		return EnvironmentsConfig{}, err
	}
	microvmProvisionTimeout, err := environmentDuration(
		"INTERNAL:ENVIRONMENT:MICROVM:PROVISION_TIMEOUT",
		"10m",
	)
	if err != nil {
		return EnvironmentsConfig{}, err
	}
	microvmDeleteTimeout, err := environmentDuration(
		"INTERNAL:ENVIRONMENT:MICROVM:DELETE_TIMEOUT",
		"3m",
	)
	if err != nil {
		return EnvironmentsConfig{}, err
	}
	microvmTTL, err := env.GetInt(
		"INTERNAL:ENVIRONMENT:MICROVM:TTL_MINUTES",
	).PositiveDefault(120)
	if err != nil {
		return EnvironmentsConfig{}, err
	}

	providerMode := strings.TrimSpace(strings.ToLower(env.GetString("INTERNAL:POD:DRIVER").Default("")))
	if providerMode == "" {
		providerMode = strings.TrimSpace(strings.ToLower(env.GetString("INTERNAL:ENVIRONMENT:PROVIDER").Default("")))
	}

	return EnvironmentsConfig{
		ProviderMode: providerMode,
		OCI:          loadOCI(),
		AWSLambda: AWSLambdaConfig{
			Endpoint:          strings.TrimSpace(env.GetString("INTERNAL:ENVIRONMENT:AWS_LAMBDA:ENDPOINT").Default("")),
			ExecutionEndpoint: strings.TrimSpace(env.GetString("INTERNAL:ENVIRONMENT:AWS_LAMBDA:EXECUTION_ENDPOINT").Default("")),
			APIKey:            strings.TrimSpace(env.GetString("INTERNAL:ENVIRONMENT:AWS_LAMBDA:API_KEY").Default("")),
			RequestTimeout:    requestTimeout,
			PollInterval:      pollInterval,
			ProvisionTimeout:  provisionTimeout,
			DeleteTimeout:     deleteTimeout,
			DefaultPort:       defaultPort,
			TTLMinutes:        ttlMinutes,
		},
		MicroVM: MicroVMConfig{
			NodeURL:          strings.TrimSpace(env.GetString("INTERNAL:ENVIRONMENT:MICROVM:NODE_URL").Default("")),
			RequestTimeout:   microvmRequestTimeout,
			PollInterval:     microvmPollInterval,
			ProvisionTimeout: microvmProvisionTimeout,
			DeleteTimeout:    microvmDeleteTimeout,
			TTLMinutes:       microvmTTL,
		},
	}, nil
}

func loadOCI() OCIConfig {
	return OCIConfig{
		Registry:               strings.TrimSpace(env.GetString("INTERNAL:OCI:REGISTRY").Default("")),
		AdvertisedRegistry:     strings.TrimSpace(env.GetString("INTERNAL:OCI:ADVERTISED_HOST").Default("")),
		PushRegistry:           strings.TrimSpace(env.GetString("INTERNAL:OCI:PUSH_REGISTRY").Default("")),
		RepositoryPrefix:       strings.TrimSpace(env.GetString("INTERNAL:OCI:REPOSITORY_PREFIX").Default("")),
		ImageBuildImpl:         strings.TrimSpace(strings.ToLower(env.GetString("INTERNAL:OCI:IMAGE_BUILD_IMPL").Default(""))),
		CodeBuildProject:       strings.TrimSpace(env.GetString("INTERNAL:OCI:CODEBUILD:PROJECT").Default("")),
		CodeBuildRegion:        strings.TrimSpace(env.GetString("INTERNAL:OCI:CODEBUILD:REGION").Default("")),
		CodeBuildRepositoryURL: strings.TrimSpace(env.GetString("INTERNAL:OCI:CODEBUILD:REPOSITORY_URL").Default("")),
	}
}

func environmentDuration(key, fallback string) (time.Duration, error) {
	raw := env.GetString(key).Default(fallback)
	duration, err := time.ParseDuration(raw)
	if err != nil || duration <= 0 {
		return 0, fmt.Errorf(
			"%s: invalid duration %q",
			env.ResolveKey(key),
			raw,
		)
	}
	return duration, nil
}
