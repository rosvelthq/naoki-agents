package wire

import (
	"testing"

	containermock "naokiagents/service/adapters/container/mock"
	imagebuilderecs "naokiagents/service/adapters/imagebuilder/ecs"
)

func TestBuildContainerRuntime_Empty(t *testing.T) {
	rt, err := buildContainerRuntime("")
	if err != nil {
		t.Fatal(err)
	}
	if rt != nil {
		t.Fatal("expected nil runtime")
	}
}

func TestBuildContainerRuntime_Mock(t *testing.T) {
	rt, err := buildContainerRuntime("mock")
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := rt.(*containermock.Runtime); !ok {
		t.Fatalf("got %T", rt)
	}
}

func TestBuildContainerRuntime_Unsupported(t *testing.T) {
	_, err := buildContainerRuntime("podman")
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestBuildImageBuilder_ECSStub(t *testing.T) {
	b, err := buildImageBuilder("", "", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := b.(*imagebuilderecs.Builder); !ok {
		t.Fatalf("got %T", b)
	}
}

func TestBuildImageBuilder_LocalRequiresRegistry(t *testing.T) {
	_, err := buildImageBuilder("localregistry", "", "", "")
	if err == nil {
		t.Fatal("expected error when registry missing")
	}
}

func TestNormalizeOCIRegistryHost(t *testing.T) {
	if got := normalizeOCIRegistryHost("https://127.0.0.1:5051/extra"); got != "127.0.0.1:5051" {
		t.Fatalf("got %q", got)
	}
}

func TestOCIRegistryPlainHTTP_Localhost(t *testing.T) {
	if !ociRegistryPlainHTTP("127.0.0.1:5051", false) {
		t.Fatal("expected plain http for loopback")
	}
	if ociRegistryPlainHTTP("registry.example.com", false) {
		t.Fatal("expected TLS for remote host")
	}
}

func TestExecutionImageRefBase_LocalRegistry(t *testing.T) {
	host, repo := executionImageRefBase("localregistry", "127.0.0.1:5051", "", "acme")
	if host != "127.0.0.1:5051" || repo != "acme/naoki-build" {
		t.Fatalf("host=%q repo=%q", host, repo)
	}
}

func TestExecutionImageRefBase_ECSUnset(t *testing.T) {
	host, repo := executionImageRefBase("", "", "", "")
	if host != "" || repo != "" {
		t.Fatalf("host=%q repo=%q", host, repo)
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
