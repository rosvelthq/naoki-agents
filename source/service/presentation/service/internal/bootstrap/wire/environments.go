package wire

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"naokiagents/service/presentation/service/internal/bootstrap/config"
	"naokiagents/service/presentation/service/internal/bootstrap/env"

	awslambda "naokiagents/service/adapters/environments/awslambda"
	dockerruntime "naokiagents/service/adapters/environments/docker"
	environmentmicrovm "naokiagents/service/adapters/environments/microvm"
	environmentmock "naokiagents/service/adapters/environments/mock"
	imagebuildercodebuild "naokiagents/service/adapters/imagebuilder/codebuild"
	imagebuilderecs "naokiagents/service/adapters/imagebuilder/ecs"
	imagebuilderlocal "naokiagents/service/adapters/imagebuilder/localregistry"
	imagebuildermicrovm "naokiagents/service/adapters/imagebuilder/microvm"
	"naokiagents/service/core/ports/output"
	"naokiagents/service/core/ports/output/pod"
)

func buildPodDriver(envCfg config.EnvironmentsConfig, defaultWorkspaceImage, environmentDomain string) (pod.Driver, error) {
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
	case "aws-lambda":
		provider, err := awslambda.NewProvider(awslambda.Config{
			BaseURL:          envCfg.AWSLambda.Endpoint,
			ExecutionBaseURL: envCfg.AWSLambda.ExecutionEndpoint,
			APIKey:           envCfg.AWSLambda.APIKey,
			RequestTimeout:   envCfg.AWSLambda.RequestTimeout,
			PollInterval:     envCfg.AWSLambda.PollInterval,
			ProvisionTimeout: envCfg.AWSLambda.ProvisionTimeout,
			DeleteTimeout:    envCfg.AWSLambda.DeleteTimeout,
			DefaultPort:      envCfg.AWSLambda.DefaultPort,
			TTLMinutes:       envCfg.AWSLambda.TTLMinutes,
		})
		if err != nil {
			return nil, fmt.Errorf("aws-lambda environments provider: %w", err)
		}
		return provider, nil
	case "microvm":
		host, repo := microvmPullRefBase(envCfg.OCI)
		provider, err := environmentmicrovm.NewProvider(environmentmicrovm.Config{
			NodeURL:             envCfg.MicroVM.NodeURL,
			RequestTimeout:      envCfg.MicroVM.RequestTimeout,
			PollInterval:        envCfg.MicroVM.PollInterval,
			ProvisionTimeout:    envCfg.MicroVM.ProvisionTimeout,
			DeleteTimeout:       envCfg.MicroVM.DeleteTimeout,
			TTLMinutes:          envCfg.MicroVM.TTLMinutes,
			OCIPullRegistryHost: host,
			OCIPullRepository:   repo,
		})
		if err != nil {
			return nil, fmt.Errorf("microvm environments provider: %w", err)
		}
		return provider, nil
	default:
		return nil, fmt.Errorf("unsupported INTERNAL__POD__DRIVER %q (want aws-lambda, docker, microvm, mock, or empty)", envCfg.ProviderMode)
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

func buildImageBuilder(ctx context.Context, envCfg config.EnvironmentsConfig) (output.ImageBuilder, error) {
	cfg := envCfg.OCI
	switch strings.TrimSpace(strings.ToLower(cfg.ImageBuildImpl)) {
	case "localregistry", "docker":
		host := normalizeOCIRegistryHost(cfg.Registry)
		if host == "" {
			return nil, fmt.Errorf("INTERNAL__OCI__IMAGE_BUILD_IMPL=%q requires INTERNAL__OCI__REGISTRY (host[:port])", cfg.ImageBuildImpl)
		}
		advHost := normalizeOCIRegistryHost(cfg.AdvertisedRegistry)
		forcePlain := env.GetBool("INTERNAL:OCI:REGISTRY_PLAIN_HTTP").Default(false)
		plain := forcePlain || ociRegistryPlainHTTP(host, false) || ociRegistryPlainHTTP(advHost, false)
		b, err := imagebuilderlocal.New(imagebuilderlocal.Config{
			RegistryHost:     host,
			AdvertisedHost:   advHost,
			RepositoryPrefix: cfg.RepositoryPrefix,
			PlainHTTP:        plain,
		})
		if err != nil {
			return nil, err
		}
		fmt.Fprintf(os.Stderr, "bootstrap: image builder wired impl=%s registry_host=%s advertised_host=%s repo_prefix=%s plain_http=%v\n",
			cfg.ImageBuildImpl, host, advHost, cfg.RepositoryPrefix, plain)
		return b, nil
	case "microvm":
		nodeURL := strings.TrimSpace(envCfg.MicroVM.NodeURL)
		if nodeURL == "" {
			return nil, fmt.Errorf("INTERNAL__OCI__IMAGE_BUILD_IMPL=microvm requires INTERNAL__ENVIRONMENT__MICROVM__NODE_URL")
		}
		host := normalizeOCIRegistryHost(cfg.Registry)
		advHost := normalizeOCIRegistryHost(cfg.AdvertisedRegistry)
		pushHost := normalizeOCIRegistryHost(cfg.PushRegistry)
		repo := ""
		useECR := false
		if u := strings.TrimSpace(cfg.CodeBuildRepositoryURL); u != "" {
			u = strings.TrimPrefix(strings.TrimPrefix(u, "https://"), "http://")
			if slash := strings.IndexByte(u, '/'); slash > 0 {
				ecrHost, ecrRepo := u[:slash], strings.Trim(u[slash+1:], "/")
				if host == "" {
					host = ecrHost
				}
				if pushHost == "" {
					pushHost = ecrHost
				}
				if advHost == "" {
					advHost = ecrHost
				}
				repo = ecrRepo
				useECR = strings.Contains(ecrHost, ".dkr.ecr.")
			}
		}
		if host == "" {
			return nil, fmt.Errorf("INTERNAL__OCI__IMAGE_BUILD_IMPL=microvm requires INTERNAL__OCI__REGISTRY or INTERNAL__OCI__CODEBUILD__REPOSITORY_URL")
		}
		if pushHost == "" {
			pushHost = advHost
		}
		if pushHost == "" {
			pushHost = host
		}
		forcePlain := env.GetBool("INTERNAL:OCI:REGISTRY_PLAIN_HTTP").Default(false)
		plain := forcePlain || ociRegistryPlainHTTP(host, false) || ociRegistryPlainHTTP(pushHost, false) || ociRegistryPlainHTTP(advHost, false)
		b, err := imagebuildermicrovm.New(imagebuildermicrovm.Config{
			NodeURL:          nodeURL,
			RegistryHost:     host,
			PushRegistryHost: pushHost,
			AdvertisedHost:   advHost,
			Repository:       repo,
			RepositoryPrefix: cfg.RepositoryPrefix,
			PlainHTTP:        plain,
			UseECR:           useECR,
			RequestTimeout:   envCfg.MicroVM.RequestTimeout,
		})
		if err != nil {
			return nil, err
		}
		fmt.Fprintf(os.Stderr, "bootstrap: image builder wired impl=microvm node=%s registry_host=%s push_host=%s advertised_host=%s repo=%s ecr=%v\n",
			nodeURL, host, pushHost, advHost, repo, useECR)
		return b, nil
	case "codebuild":
		builder, err := imagebuildercodebuild.New(ctx, imagebuildercodebuild.Config{
			Region:        cfg.CodeBuildRegion,
			ProjectName:   cfg.CodeBuildProject,
			RepositoryURL: cfg.CodeBuildRepositoryURL,
		})
		if err != nil {
			return nil, err
		}
		fmt.Fprintf(os.Stderr, "bootstrap: image builder wired impl=codebuild project=%s repository=%s\n",
			cfg.CodeBuildProject, cfg.CodeBuildRepositoryURL)
		return builder, nil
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
	case "localregistry", "docker", "microvm":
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
	case "127.0.0.1", "localhost", "host.lima.internal":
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

// microvmPullRefBase resolves ECR host/repo for bare sha256 digests. Local
// registry uses ociImageRefBase; stage microvm/codebuild uses CODEBUILD__REPOSITORY_URL.
func microvmPullRefBase(cfg config.OCIConfig) (string, string) {
	if host, repo := ociImageRefBase(
		cfg.ImageBuildImpl,
		cfg.Registry,
		cfg.AdvertisedRegistry,
		cfg.RepositoryPrefix,
	); host != "" {
		// Prefer explicit stage ECR repo when IMAGE_BUILD_IMPL=microvm.
		if ref := strings.TrimSpace(cfg.CodeBuildRepositoryURL); ref != "" &&
			strings.TrimSpace(strings.ToLower(cfg.ImageBuildImpl)) == "microvm" {
			ref = strings.TrimPrefix(strings.TrimPrefix(ref, "https://"), "http://")
			if slash := strings.IndexByte(ref, '/'); slash > 0 {
				return ref[:slash], strings.Trim(ref[slash+1:], "/")
			}
		}
		return host, repo
	}
	ref := strings.TrimSpace(cfg.CodeBuildRepositoryURL)
	ref = strings.TrimPrefix(ref, "https://")
	ref = strings.TrimPrefix(ref, "http://")
	slash := strings.IndexByte(ref, '/')
	if slash <= 0 {
		return "", ""
	}
	return ref[:slash], strings.Trim(ref[slash+1:], "/")
}
