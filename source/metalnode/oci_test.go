package main

import (
	"archive/tar"
	"bytes"
	"context"
	"io"
	"math/rand"
	"net/http/httptest"
	"os"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/google/go-containerregistry/pkg/name"
	"github.com/google/go-containerregistry/pkg/registry"
	"github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/empty"
	"github.com/google/go-containerregistry/pkg/v1/mutate"
	"github.com/google/go-containerregistry/pkg/v1/random"
	"github.com/google/go-containerregistry/pkg/v1/remote"
)

func TestOCICommandsUseRequestedPlatformOverHTTP(t *testing.T) {
	if runtime.GOARCH != "amd64" && runtime.GOARCH != "arm64" {
		t.Skipf("test index contains only amd64 and arm64, got %s", runtime.GOARCH)
	}

	server := httptest.NewServer(registry.New())
	defer server.Close()
	host := strings.TrimPrefix(server.URL, "http://")
	t.Setenv("NAOKI_OCI_INSECURE_REGISTRIES", host)

	ref, err := name.ParseReference(host+"/test/platforms:latest", name.Insecure)
	if err != nil {
		t.Fatal(err)
	}

	startConfig := v1.Config{
		Entrypoint: []string{"/bin/sh", "-c"},
		Cmd:        []string{"echo hi"},
		WorkingDir: "/app",
		Env:        []string{"A=1", "B=two"},
	}
	amd64 := ociTestImage(t, 1, startConfig)
	arm64 := ociTestImage(t, 2, startConfig)
	index := mutate.AppendManifests(empty.Index,
		mutate.IndexAddendum{Add: amd64, Descriptor: v1.Descriptor{Platform: &v1.Platform{OS: "linux", Architecture: "amd64"}}},
		mutate.IndexAddendum{Add: arm64, Descriptor: v1.Descriptor{Platform: &v1.Platform{OS: "linux", Architecture: "arm64"}}},
	)
	if err := remote.WriteIndex(ref, index); err != nil {
		t.Fatalf("push index: %v", err)
	}

	selected, other := amd64, arm64
	if runtime.GOARCH == "arm64" {
		selected, other = arm64, amd64
	}

	t.Run("config digest", func(t *testing.T) {
		want, err := selected.ConfigName()
		if err != nil {
			t.Fatal(err)
		}
		var stdout, stderr bytes.Buffer
		if code := runOCIWithIO(context.Background(), []string{"config-digest", ref.Name()}, &stdout, &stderr); code != 0 {
			t.Fatalf("code=%d stderr=%s", code, stderr.String())
		}
		if got := stdout.String(); got != want.String()+"\n" {
			t.Fatalf("config digest=%q want %q", got, want.String()+"\n")
		}
	})

	t.Run("start config", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		if code := runOCIWithIO(context.Background(), []string{"start-config", ref.Name()}, &stdout, &stderr); code != 0 {
			t.Fatalf("code=%d stderr=%s", code, stderr.String())
		}
		const want = "/bin/sh\n-c\n---\necho hi\n---\n/app\n---\nA=1\nB=two\n"
		if got := stdout.String(); got != want {
			t.Fatalf("start config=%q want %q", got, want)
		}
	})

	t.Run("export", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		if code := runOCIWithIO(context.Background(), []string{"export", ref.Name()}, &stdout, &stderr); code != 0 {
			t.Fatalf("code=%d stderr=%s", code, stderr.String())
		}
		got := ociTarFiles(t, bytes.NewReader(stdout.Bytes()))
		want := ociImageFiles(t, selected)
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("exported files=%v want platform files=%v", got, want)
		}
		if reflect.DeepEqual(got, ociImageFiles(t, other)) {
			t.Fatal("exported the other platform's layer")
		}
	})
}

func ociTestImage(t *testing.T, seed int64, config v1.Config) v1.Image {
	t.Helper()
	img, err := random.Image(64, 1, random.WithSource(rand.NewSource(seed)))
	if err != nil {
		t.Fatal(err)
	}
	configFile, err := img.ConfigFile()
	if err != nil {
		t.Fatal(err)
	}
	configFile.Config = config
	img, err = mutate.ConfigFile(img, configFile)
	if err != nil {
		t.Fatal(err)
	}
	return img
}

func ociImageFiles(t *testing.T, img v1.Image) map[string]string {
	t.Helper()
	tar := mutate.Extract(img)
	defer tar.Close()
	return ociTarFiles(t, tar)
}

func ociTarFiles(t *testing.T, r io.Reader) map[string]string {
	t.Helper()
	files := make(map[string]string)
	tr := tar.NewReader(r)
	for {
		header, err := tr.Next()
		if err == io.EOF {
			return files
		}
		if err != nil {
			t.Fatal(err)
		}
		if header.Typeflag != tar.TypeReg {
			continue
		}
		contents, err := io.ReadAll(tr)
		if err != nil {
			t.Fatal(err)
		}
		files[header.Name] = string(contents)
	}
}

func TestEnsureDockerConfigHomeFillsAMissingHome(t *testing.T) {
	t.Setenv("DOCKER_CONFIG", "")
	t.Setenv("HOME", "")
	ensureDockerConfigHome(func() (string, error) { return "/root", nil })
	if got := os.Getenv("HOME"); got != "/root" {
		t.Fatalf("HOME = %q, want /root", got)
	}
}

func TestEnsureDockerConfigHomeKeepsWhatIsSet(t *testing.T) {
	t.Setenv("DOCKER_CONFIG", "")
	t.Setenv("HOME", "/home/me")
	ensureDockerConfigHome(func() (string, error) { return "/root", nil })
	if got := os.Getenv("HOME"); got != "/home/me" {
		t.Fatalf("HOME = %q, want it untouched", got)
	}
}
