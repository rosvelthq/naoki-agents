package wire

import (
	"testing"

	"naokiagents/service/presentation/service/internal/bootstrap/config"

	awslambda "naokiagents/service/adapters/environments/awslambda"
	dockerruntime "naokiagents/service/adapters/environments/docker"
	environmentmicrovm "naokiagents/service/adapters/environments/microvm"
	environmentmock "naokiagents/service/adapters/environments/mock"
	imagebuilderecs "naokiagents/service/adapters/imagebuilder/ecs"
)

func TestBuildEnvironmentsProvider_Empty(t *testing.T) {
	rt, err := buildEnvironmentsProvider(config.EnvironmentsConfig{}, "", "localhost")
	if err != nil {
		t.Fatal(err)
	}
	if rt != nil {
		t.Fatal("expected nil runtime")
	}
}

func TestBuildEnvironmentsProvider_Mock(t *testing.T) {
	rt, err := buildEnvironmentsProvider(config.EnvironmentsConfig{ProviderMode: "mock"}, "", "localhost")
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := rt.(*environmentmock.Provider); !ok {
		t.Fatalf("got %T", rt)
	}
}

func TestBuildEnvironmentsProvider_AWSLambda(t *testing.T) {
	rt, err := buildEnvironmentsProvider(config.EnvironmentsConfig{
		ProviderMode: "aws-lambda",
		AWSLambda: config.AWSLambdaConfig{
			Endpoint: "http://127.0.0.1:8088",
		},
	}, "", "localhost")
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := rt.(*awslambda.Provider); !ok {
		t.Fatalf("got %T", rt)
	}
}

func TestBuildEnvironmentsProvider_AWSLambdaRequiresEndpoint(t *testing.T) {
	_, err := buildEnvironmentsProvider(config.EnvironmentsConfig{
		ProviderMode: "aws-lambda",
	}, "", "localhost")
	if err == nil {
		t.Fatal("expected missing endpoint error")
	}
}

func TestBuildEnvironmentsProvider_MicroVM(t *testing.T) {
	rt, err := buildEnvironmentsProvider(config.EnvironmentsConfig{
		ProviderMode: "microvm",
		MicroVM: config.MicroVMConfig{
			NodeURL: "http://127.0.0.1:8090",
		},
	}, "", "localhost")
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := rt.(*environmentmicrovm.Provider); !ok {
		t.Fatalf("got %T", rt)
	}
}

func TestBuildEnvironmentsProvider_MicroVMRequiresNodeURL(t *testing.T) {
	_, err := buildEnvironmentsProvider(config.EnvironmentsConfig{
		ProviderMode: "microvm",
	}, "", "localhost")
	if err == nil {
		t.Fatal("expected missing node URL error")
	}
}

func TestBuildEnvironmentsProvider_Unsupported(t *testing.T) {
	_, err := buildEnvironmentsProvider(config.EnvironmentsConfig{ProviderMode: "podman"}, "", "localhost")
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestGuardEnvironmentDaemonSocketMount(t *testing.T) {
	for _, domain := range []string{"localhost", "127.0.0.1", "previews.localhost"} {
		if err := guardEnvironmentDaemonSocketMount(domain); err != nil {
			t.Fatalf("domain %q: %v", domain, err)
		}
	}
	for _, domain := range []string{"", "naoki.example.com", "localhost.example.com"} {
		if err := guardEnvironmentDaemonSocketMount(domain); err == nil {
			t.Fatalf("domain %q: expected refusal", domain)
		}
	}
}

func TestDockerProviderConfig_DaemonSocketMount(t *testing.T) {
	cfg := dockerProviderConfig(config.EnvironmentsConfig{}, "", true)
	if len(cfg.EnvironmentHostBindMounts) != 1 {
		t.Fatalf("mounts = %+v", cfg.EnvironmentHostBindMounts)
	}
	if !cfg.EnvironmentHostBindMounts[0].ReadOnly {
		t.Fatal("expected read-only daemon socket bind")
	}
}

func TestBuildImageBuilder_ECSStub(t *testing.T) {
	b, err := buildImageBuilder(t.Context(), config.EnvironmentsConfig{})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := b.(*imagebuilderecs.Builder); !ok {
		t.Fatalf("got %T", b)
	}
}

func TestBuildImageBuilder_LocalRequiresRegistry(t *testing.T) {
	_, err := buildImageBuilder(t.Context(), config.EnvironmentsConfig{
		OCI: config.OCIConfig{ImageBuildImpl: "localregistry"},
	})
	if err == nil {
		t.Fatal("expected error when registry missing")
	}
}

func TestBuildImageBuilder_MicroVMRequiresNodeURL(t *testing.T) {
	_, err := buildImageBuilder(t.Context(), config.EnvironmentsConfig{
		OCI: config.OCIConfig{
			ImageBuildImpl: "microvm",
			Registry:       "127.0.0.1:11032",
		},
	})
	if err == nil {
		t.Fatal("expected error when node URL missing")
	}
}

func TestNormalizeOCIRegistryHost(t *testing.T) {
	if got := normalizeOCIRegistryHost("https://127.0.0.1:11032/extra"); got != "127.0.0.1:11032" {
		t.Fatalf("got %q", got)
	}
}

func TestOCIRegistryPlainHTTP_Localhost(t *testing.T) {
	if !ociRegistryPlainHTTP("127.0.0.1:11032", false) {
		t.Fatal("expected plain http for loopback")
	}
	if ociRegistryPlainHTTP("registry.example.com", false) {
		t.Fatal("expected TLS for remote host")
	}
}

func TestDockerProviderConfig_LocalRegistry(t *testing.T) {
	cfg := dockerProviderConfig(config.EnvironmentsConfig{
		OCI: config.OCIConfig{
			ImageBuildImpl:   "localregistry",
			Registry:         "127.0.0.1:11032",
			RepositoryPrefix: "acme",
		},
	}, "docker.io/library/alpine:3.19", false)
	if cfg.OCIPullRegistryHost != "127.0.0.1:11032" || cfg.OCIPullRepository != "acme/naoki-build" {
		t.Fatalf("host=%q repo=%q", cfg.OCIPullRegistryHost, cfg.OCIPullRepository)
	}
	if cfg.DefaultWorkspaceImage != "docker.io/library/alpine:3.19" {
		t.Fatalf("workspace image = %q", cfg.DefaultWorkspaceImage)
	}
}

func TestDockerProviderConfig_ECSUnset(t *testing.T) {
	cfg := dockerProviderConfig(config.EnvironmentsConfig{}, "", false)
	if cfg.OCIPullRegistryHost != "" || cfg.OCIPullRepository != "" {
		t.Fatalf("host=%q repo=%q", cfg.OCIPullRegistryHost, cfg.OCIPullRepository)
	}
	if cfg.ResourceNamePrefix != dockerruntime.DefaultResourceNamePrefix {
		t.Fatalf("ResourceNamePrefix = %q, want %q", cfg.ResourceNamePrefix, dockerruntime.DefaultResourceNamePrefix)
	}
}

func TestExecutionImageRefBase_LocalRegistry(t *testing.T) {
	host, repo := ociImageRefBase("localregistry", "127.0.0.1:11032", "", "acme")
	if host != "127.0.0.1:11032" || repo != "acme/naoki-build" {
		t.Fatalf("host=%q repo=%q", host, repo)
	}
}

func TestExecutionImageRefBase_ECSUnset(t *testing.T) {
	host, repo := ociImageRefBase("", "", "", "")
	if host != "" || repo != "" {
		t.Fatalf("host=%q repo=%q", host, repo)
	}
}

func TestMicrovmPullRefBase_CodeBuildECR(t *testing.T) {
	host, repo := microvmPullRefBase(config.OCIConfig{
		ImageBuildImpl:         "codebuild",
		CodeBuildRepositoryURL: "111111111111.dkr.ecr.us-east-1.amazonaws.com/naoki-stage/environments",
	})
	wantHost := "111111111111.dkr.ecr.us-east-1.amazonaws.com"
	wantRepo := "naoki-stage/environments"
	if host != wantHost || repo != wantRepo {
		t.Fatalf("host=%q repo=%q want %q %q", host, repo, wantHost, wantRepo)
	}
}

func TestMissingJobPrereqs(t *testing.T) {
	reasons := missingJobPrereqs(nil, nil)
	if len(reasons) != 2 {
		t.Fatalf("reasons = %v", reasons)
	}
}

func TestUsingLocalRegistry(t *testing.T) {
	if !usingLocalRegistry("docker") {
		t.Fatal("docker should count as local registry")
	}
	if usingLocalRegistry("ecs") {
		t.Fatal("ecs should not")
	}
}
