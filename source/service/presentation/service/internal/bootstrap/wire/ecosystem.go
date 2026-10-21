package wire

import (
	"context"
	"fmt"
	"strings"
	"time"

	"naokiagents/service/presentation/service/internal/bootstrap/config"
	"naokiagents/service/presentation/service/internal/bootstrap/dependencies"
	"naokiagents/service/presentation/service/internal/bootstrap/env"
	"naokiagents/services/ecosystem/docker"
	"naokiagents/services/ecosystem/mock"
	"naokiagents/services/ecosystem/remote"
)

func buildEcosystem(envCfg config.EnvironmentsConfig, defaultWorkspaceImage, environmentDomain string) (dependencies.EcosystemService, error) {
	mode := strings.TrimSpace(strings.ToLower(envCfg.ProviderMode))
	switch mode {
	case "":
		return nil, nil
	case "docker":
		mountDaemonSocket := env.GetBool("INTERNAL:ENVIRONMENT:MOUNT_DOCKER_SOCKET").Default(false)
		if mountDaemonSocket {
			if err := guardEnvironmentDaemonSocketMount(environmentDomain); err != nil {
				return nil, err
			}
		}
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		svc, err := docker.New(ctx, dockerProviderConfig(envCfg, defaultWorkspaceImage, mountDaemonSocket))
		if err != nil {
			return nil, fmt.Errorf("docker environments provider: %w", err)
		}
		return svc, nil
	case "mock":
		return mock.New()
	case "microvm":
		return buildRemoteEcosystem(envCfg)
	default:
		return nil, fmt.Errorf("unsupported INTERNAL__POD__DRIVER %q (want docker, microvm, mock, or empty)", envCfg.ProviderMode)
	}
}

func buildRemoteEcosystem(envCfg config.EnvironmentsConfig) (dependencies.EcosystemService, error) {
	// Metal speaks the contract directly: services/ecosystem/remote implements it
	// against the same nknode the legacy microvm driver talked to, with a declaration
	// that is a strict superset of what that driver reports today
	// (it adds CapTTL and CapDiskLimit and lacks CapIncarnationRefs).
	//
	// The config key stays INTERNAL__POD__DRIVER=microvm so no deployment has to
	// be touched to get here.
	//
	// One behaviour does change, and it is the point rather than a side effect:
	// TTL now comes from the Spec the caller passed instead of a single
	// INTERNAL__ENVIRONMENT__MICROVM__TTL_MINUTES for every ecosystem. The product
	// already asks for a TTL everywhere it provisions; the legacy driver dropped it
	// on the floor and told the node its own number. One knob that the product
	// agrees with beats two that disagree.
	host, repo := microvmPullRefBase(envCfg.OCI)
	svc, err := remote.New(
		envCfg.MicroVM.NodeURL,
		remote.WithBearerToken(envCfg.MicroVM.NodeToken),
		remote.WithProvisionTimeout(envCfg.MicroVM.ProvisionTimeout),
		remote.WithRequestTimeout(envCfg.MicroVM.RequestTimeout),
		remote.WithDestroyTimeout(envCfg.MicroVM.DeleteTimeout),
		remote.WithPullRefBase(host, repo),
	)
	if err != nil {
		return nil, fmt.Errorf("metal ecosystem service: %w", err)
	}
	return svc, nil
}
