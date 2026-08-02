package wire

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"naokiagents/service/presentation/service/internal/bootstrap/config"
	"naokiagents/service/presentation/service/internal/bootstrap/env"

	dockerruntime "naokiagents/service/adapters/environments/docker"
	environmentmock "naokiagents/service/adapters/environments/mock"
	imagebuilderecs "naokiagents/service/adapters/imagebuilder/ecs"
	imagebuilderlocal "naokiagents/service/adapters/imagebuilder/localregistry"
	"naokiagents/service/core/ports/output"
)

func buildEnvironmentsProvider(envCfg config.EnvironmentsConfig, defaultWorkspaceImage, environmentDomain string) (output.EnvironmentsProvider, error) {
	switch strings.TrimSpace(strings.ToLower(envCfg.ProviderMode)) {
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
		p, err := dockerruntime.NewProvider(ctx, dockerProviderConfig(envCfg, defaultWorkspaceImage, mountDaemonSocket))
		if err != nil {
			return nil, fmt.Errorf("docker environments provider: %w", err)
		}
		return p, nil
	case "mock":
		return environmentmock.NewProvider(), nil
	default:
		return nil, fmt.Errorf("unsupported INTERNAL__ENVIRONMENT__PROVIDER %q (want docker, mock, or empty)", envCfg.ProviderMode)
	}
}

// guardEnvironmentDaemonSocketMount fails bootstrap when the docker.sock bind is
// enabled outside local development. A read-only bind does not limit the Docker API:
// any environment container that reaches the socket controls the host. There is no
// production override on purpose — never enable this flag outside trusted local dev.
func guardEnvironmentDaemonSocketMount(environmentDomain string) error {
	if !localEnvironmentDomain(environmentDomain) {
		return fmt.Errorf(
			"INTERNAL__ENVIRONMENT__MOUNT_DOCKER_SOCKET=true is restricted to local development"+
				" (docker.sock grants host-level control) but INTERNAL__ENVIRONMENT__DOMAIN=%q is not local"+
				" — unset the flag or use a localhost environment domain",
			environmentDomain,
		)
	}
	fmt.Fprintln(os.Stderr, "bootstrap: WARNING environment containers mount docker.sock"+
		" (INTERNAL__ENVIRONMENT__MOUNT_DOCKER_SOCKET=true) — the daemon socket grants host-level"+
		" control; keep this to trusted local dev only")
	return nil
}

func localEnvironmentDomain(domain string) bool {
	host := strings.ToLower(strings.TrimSpace(domain))
	return host == "localhost" || host == "127.0.0.1" || strings.HasSuffix(host, ".localhost")
}

func dockerProviderConfig(envCfg config.EnvironmentsConfig, defaultWorkspaceImage string, mountDaemonSocket bool) dockerruntime.Config {
	cfg := dockerruntime.Config{
		// Naoki API presentation: keep historic njob-* Docker names.
		ResourceNamePrefix: dockerruntime.DefaultResourceNamePrefix,
	}
	host, repo := ociImageRefBase(
		envCfg.OCI.ImageBuildImpl,
		envCfg.OCI.Registry,
		envCfg.OCI.AdvertisedRegistry,
		envCfg.OCI.RepositoryPrefix,
	)
	cfg.OCIPullRegistryHost = host
	cfg.OCIPullRepository = repo
	if img := strings.TrimSpace(defaultWorkspaceImage); img != "" {
		cfg.DefaultWorkspaceImage = img
	}
	if mountDaemonSocket {
		cfg.EnvironmentHostBindMounts = []dockerruntime.HostBindMount{dockerruntime.DefaultEnvironmentDaemonSocketMount()}
		if root := strings.TrimSpace(env.GetString("INTERNAL:ENVIRONMENT:DOCKER_WORKSPACE_ROOT").Default("")); root != "" {
			cfg.EnvironmentDockerWorkspaceRoot = root
		}
	}
	return cfg
}

func buildImageBuilder(impl, registry, advertisedRegistry, repositoryPrefix string) (output.ImageBuilder, error) {
	switch strings.TrimSpace(strings.ToLower(impl)) {
	case "localregistry", "docker":
		host := normalizeOCIRegistryHost(registry)
		if host == "" {
			return nil, fmt.Errorf("INTERNAL__OCI__IMAGE_BUILD_IMPL=%q requires INTERNAL__OCI__REGISTRY (host[:port])", impl)
		}
		advHost := normalizeOCIRegistryHost(advertisedRegistry)
		forcePlain := env.GetBool("INTERNAL:OCI:REGISTRY_PLAIN_HTTP").Default(false)
		plain := forcePlain || ociRegistryPlainHTTP(host, false) || ociRegistryPlainHTTP(advHost, false)
		b, err := imagebuilderlocal.New(imagebuilderlocal.Config{
			RegistryHost:     host,
			AdvertisedHost:   advHost,
			RepositoryPrefix: repositoryPrefix,
			PlainHTTP:        plain,
		})
		if err != nil {
			return nil, err
		}
		fmt.Fprintf(os.Stderr, "bootstrap: image builder wired impl=%s registry_host=%s advertised_host=%s repo_prefix=%s plain_http=%v\n",
			impl, host, advHost, repositoryPrefix, plain)
		return b, nil
	default:
		fmt.Fprintln(os.Stderr, "bootstrap: image builder wired impl=ecs_stub")
		return imagebuilderecs.NewBuilder(), nil
	}
}

func sessionCORSExtraOrigins() []string {
	raw := strings.TrimSpace(env.GetString("INTERNAL:ENVIRONMENT:SESSION_CORS_ORIGINS").Default(""))
	if raw == "" {
		return nil
	}
	var out []string
	for _, part := range strings.Split(raw, ",") {
		if s := strings.TrimSpace(part); s != "" {
			out = append(out, s)
		}
	}
	return out
}

func usingLocalRegistry(impl string) bool {
	switch strings.TrimSpace(strings.ToLower(impl)) {
	case "localregistry", "docker":
		return true
	default:
		return false
	}
}

func normalizeOCIRegistryHost(s string) string {
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(s, "http://")
	s = strings.TrimPrefix(s, "https://")
	if i := strings.IndexByte(s, '/'); i >= 0 {
		s = s[:i]
	}
	return strings.TrimSuffix(strings.TrimSpace(s), "/")
}

func ociRegistryPlainHTTP(host string, forcePlain bool) bool {
	if forcePlain {
		return true
	}
	h := strings.Split(strings.TrimSpace(host), ":")[0]
	h = strings.ToLower(h)
	switch h {
	case "127.0.0.1", "localhost":
		return true
	default:
		return false
	}
}

func ociImageRefBase(impl, registry, advertised, prefix string) (string, string) {
	if !usingLocalRegistry(impl) {
		return "", ""
	}
	host := normalizeOCIRegistryHost(advertised)
	if host == "" {
		host = normalizeOCIRegistryHost(registry)
	}
	if host == "" {
		return "", ""
	}
	prefix = strings.Trim(strings.TrimSpace(prefix), "/")
	if prefix == "" {
		prefix = "naoki"
	}
	return host, prefix + "/naoki-build"
}
