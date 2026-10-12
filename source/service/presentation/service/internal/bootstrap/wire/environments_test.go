package wire

import (
	"testing"

	"naokiagents/service/presentation/service/internal/bootstrap/config"
	"naokiagents/services/ecosystem"
	"naokiagents/services/ecosystem/remote"

	imagebuilderecs "naokiagents/service/adapters/imagebuilder/ecs"
	dockerruntime "naokiagents/services/ecosystem/docker"
	environmentmock "naokiagents/services/ecosystem/mock"
)

func TestBuildEcosystem_Empty(t *testing.T) {
	rt, err := buildEcosystem(config.EnvironmentsConfig{}, "", "localhost")
	if err != nil {
		t.Fatal(err)
	}
	if rt != nil {
		t.Fatal("expected nil runtime")
	}
}

func TestBuildEcosystem_Mock(t *testing.T) {
	rt, err := buildEcosystem(config.EnvironmentsConfig{ProviderMode: "mock"}, "", "localhost")
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := rt.(*environmentmock.Adapter); !ok {
		t.Fatalf("got %T", rt)
	}
}

// Metal builds the remote service directly.
func TestBuildEcosystem_MicroVMBuildsRemoteDriver(t *testing.T) {
	rt, err := buildEcosystem(config.EnvironmentsConfig{
		ProviderMode: "microvm",
		MicroVM:      config.MicroVMConfig{NodeURL: "http://127.0.0.1:8090"},
	}, "", "localhost")
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := rt.(*remote.Driver); !ok {
		t.Fatalf("got %T, want *remote.Driver", rt)
	}
}

func TestBuildEcosystem_MicroVMHonorsSpecTTL(t *testing.T) {
	rt, err := buildEcosystem(config.EnvironmentsConfig{
		ProviderMode: "microvm",
		MicroVM:      config.MicroVMConfig{NodeURL: "http://127.0.0.1:8090", TTLMinutes: 120},
	}, "", "localhost")
	if err != nil {
		t.Fatal(err)
	}
	if !rt.Declaration().Supports(ecosystem.CapTTL) {
		t.Fatal("microVM driver still replaces Spec.TTL with the fixed configured TTL")
	}
}

func TestBuildEcosystem_MicroVMIsTheRemoteDriver(t *testing.T) {
	svc, err := buildEcosystem(config.EnvironmentsConfig{
		ProviderMode: "microvm",
		MicroVM:      config.MicroVMConfig{NodeURL: "http://127.0.0.1:8090"},
	}, "", "localhost")
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := svc.(*remote.Driver); !ok {
		t.Fatalf("got %T, want *remote.Driver", svc)
	}
	// The declaration the product reads must be the node's, not the bridge's.
	if got := svc.Declaration().Driver; got != "remote" {
		t.Fatalf("declaration driver = %q", got)
	}
}

func TestBuildEcosystem_MicroVMRequiresNodeURL(t *testing.T) {
	_, err := buildEcosystem(config.EnvironmentsConfig{ProviderMode: "microvm"}, "", "localhost")
	if err == nil {
		t.Fatal("expected missing node URL error")
	}
}

func TestBuildEcosystem_Unsupported(t *testing.T) {
	_, err := buildEcosystem(config.EnvironmentsConfig{ProviderMode: "podman"}, "", "localhost")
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
