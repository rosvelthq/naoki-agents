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

func buildEnvironmentsProvider(envCfg config.EnvironmentsConfig, defaultWorkspaceImage string) (output.EnvironmentsProvider, error) {
	switch strings.TrimSpace(strings.ToLower(envCfg.ProviderMode)) {
	case "":
		return nil, nil
	case "docker":
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		p, err := dockerruntime.NewProvider(ctx, dockerProviderConfig(envCfg, defaultWorkspaceImage))
		if err != nil {
			return nil, fmt.Errorf("docker environments provider: %w", err)
		}
		return p, nil
	case "mock":
		return environmentmock.NewProvider(), nil
	default:
		return nil, fmt.Errorf("unsupported NAOKI_ENVIRONMENTS_PROVIDER %q (want docker, mock, or empty)", envCfg.ProviderMode)
	}
}

func dockerProviderConfig(envCfg config.EnvironmentsConfig, defaultWorkspaceImage string) dockerruntime.Config {
	cfg := dockerruntime.Config{}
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
	return cfg
}

func buildImageBuilder(impl, registry, advertisedRegistry, repositoryPrefix string) (output.ImageBuilder, error) {
	switch strings.TrimSpace(strings.ToLower(impl)) {
	case "localregistry", "docker":
		host := normalizeOCIRegistryHost(registry)
		if host == "" {
			return nil, fmt.Errorf("NAOKI_IMAGE_BUILD_IMPL=%q requires NAOKI_OCI_REGISTRY (host[:port])", impl)
		}
		advHost := normalizeOCIRegistryHost(advertisedRegistry)
		forcePlain := env.GetBool("NAOKI_OCI_REGISTRY_PLAIN_HTTP").Default(false)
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
