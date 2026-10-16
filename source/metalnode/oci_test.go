package main

import (
	"archive/tar"
	"bytes"
	"context"
	"io"
	"math/rand"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"sync"
	"testing"

	"github.com/google/go-containerregistry/pkg/name"
	"github.com/google/go-containerregistry/pkg/registry"
	"github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/empty"
	"github.com/google/go-containerregistry/pkg/v1/layout"
	"github.com/google/go-containerregistry/pkg/v1/mutate"
	"github.com/google/go-containerregistry/pkg/v1/random"
	"github.com/google/go-containerregistry/pkg/v1/remote"
	"github.com/google/go-containerregistry/pkg/v1/types"
)

func TestOCIBuildCreatesStableSingleLayerLayout(t *testing.T) {
	tarBytes := ociBuildTestTar(t)
	build := func(out string) (string, v1.Image) {
		t.Helper()
		var stdout, stderr bytes.Buffer
		code := runOCIBuildWithIO(
			[]string{"--cmd", `["/bin/sh"]`, "--out", out},
			bytes.NewReader(tarBytes),
			&stdout,
			&stderr,
		)
		if code != 0 {
			t.Fatalf("oci-build code=%d stderr=%s", code, stderr.String())
		}
		return strings.TrimSpace(stdout.String()), readOCITestLayoutImage(t, out)
	}

	firstDigest, first := build(filepath.Join(t.TempDir(), "first"))
	layers, err := first.Layers()
	if err != nil {
		t.Fatal(err)
	}
	if len(layers) != 1 {
		t.Fatalf("layers=%d, want 1", len(layers))
	}
	wantFiles := map[string]string{
		"etc/message":  "hello\n",
		"usr/bin/tool": "tool bytes",
	}
	if got := ociImageFiles(t, first); !reflect.DeepEqual(got, wantFiles) {
		t.Fatalf("files=%v, want %v", got, wantFiles)
	}
	config, err := first.ConfigFile()
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(config.Config.Cmd, []string{"/bin/sh"}) {
		t.Fatalf("Config.Cmd=%v, want [/bin/sh]", config.Config.Cmd)
	}
	if config.Config.WorkingDir != "" {
		t.Fatalf("Config.WorkingDir=%q, want empty", config.Config.WorkingDir)
	}
	if config.OS != "linux" || config.Architecture != runtime.GOARCH {
		t.Fatalf("platform=%s/%s, want linux/%s", config.OS, config.Architecture, runtime.GOARCH)
	}
	configDigest, err := first.ConfigName()
	if err != nil {
		t.Fatal(err)
	}
	if firstDigest != configDigest.String() {
		t.Fatalf("printed digest=%q, want %q", firstDigest, configDigest)
	}

	secondDigest, _ := build(filepath.Join(t.TempDir(), "second"))
	if secondDigest != firstDigest {
		t.Fatalf("same input digest=%q, want stable %q", secondDigest, firstDigest)
	}
}

func TestOCIPushPublishesLayoutManifestDigest(t *testing.T) {
	server := httptest.NewServer(registry.New())
	defer server.Close()
	host := strings.TrimPrefix(server.URL, "http://")
	t.Setenv("NAOKI_OCI_INSECURE_REGISTRIES", host)

	img, err := random.Image(128, 2, random.WithSource(rand.NewSource(30)))
	if err != nil {
		t.Fatal(err)
	}
	layoutDir := filepath.Join(t.TempDir(), "layout")
	writeOCITestLayout(t, layoutDir, img)
	dest := host + "/test/oci-push:latest"
	var stdout, stderr bytes.Buffer
	if code := runOCIPushWithIO(context.Background(), []string{"--layout", layoutDir, "--dest", dest}, &stdout, &stderr); code != 0 {
		t.Fatalf("oci-push code=%d stderr=%s", code, stderr.String())
	}
	wantDigest, err := img.Digest()
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(stdout.String()); got != wantDigest.String() {
		t.Fatalf("printed digest=%q, want %q", got, wantDigest)
	}
	ref, err := name.ParseReference(dest, name.Insecure)
	if err != nil {
		t.Fatal(err)
	}
	pulled, err := remote.Image(ref)
	if err != nil {
		t.Fatalf("pull pushed image: %v", err)
	}
	pulledDigest, err := pulled.Digest()
	if err != nil {
		t.Fatal(err)
	}
	if pulledDigest != wantDigest {
		t.Fatalf("pulled digest=%s, want %s", pulledDigest, wantDigest)
	}
}

func TestOCIPushUsesPlainHTTPForConfiguredInsecureRegistry(t *testing.T) {
	requests := make(chan struct{}, 1)
	registryHandler := registry.New()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case requests <- struct{}{}:
		default:
		}
		registryHandler.ServeHTTP(w, r)
	}))
	defer server.Close()
	host := strings.TrimPrefix(server.URL, "http://")
	t.Setenv("NAOKI_OCI_INSECURE_REGISTRIES", host)

	img, err := random.Image(64, 1, random.WithSource(rand.NewSource(31)))
	if err != nil {
		t.Fatal(err)
	}
	layoutDir := filepath.Join(t.TempDir(), "layout")
	writeOCITestLayout(t, layoutDir, img)
	if _, err := pushOCIImage(context.Background(), layoutDir, host+"/test/plain-http:latest"); err != nil {
		t.Fatalf("push to insecure registry: %v", err)
	}
	select {
	case <-requests:
	default:
		t.Fatal("insecure HTTP registry received no request")
	}
}

func ociBuildTestTar(t *testing.T) []byte {
	t.Helper()
	var contents bytes.Buffer
	w := tar.NewWriter(&contents)
	for _, file := range []struct {
		name string
		body string
	}{
		{name: "etc/message", body: "hello\n"},
		{name: "usr/bin/tool", body: "tool bytes"},
	} {
		header := &tar.Header{Name: file.name, Mode: 0o644, Size: int64(len(file.body))}
		if err := w.WriteHeader(header); err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(w, file.body); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return contents.Bytes()
}

func writeOCITestLayout(t *testing.T, dir string, img v1.Image) {
	t.Helper()
	layoutPath, err := layout.Write(dir, empty.Index)
	if err != nil {
		t.Fatal(err)
	}
	if err := layoutPath.AppendImage(img); err != nil {
		t.Fatal(err)
	}
}

func readOCITestLayoutImage(t *testing.T, dir string) v1.Image {
	t.Helper()
	img, err := singleOCILayoutImage(dir)
	if err != nil {
		t.Fatal(err)
	}
	return img
}

func TestOCICommandsUseRequestedPlatformOverHTTP(t *testing.T) {
	if runtime.GOARCH != "amd64" && runtime.GOARCH != "arm64" {
		t.Skipf("test index contains only amd64 and arm64, got %s", runtime.GOARCH)
	}
	t.Setenv("NAOKI_OCI_CACHE_DIR", t.TempDir())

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
	configFile.OS = "linux"
	configFile.Architecture = runtime.GOARCH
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

func TestOCIExportCachesLayerBlobs(t *testing.T) {
	server, counter, host := newOCITestRegistry(t)
	defer server.Close()
	t.Setenv("NAOKI_OCI_CACHE_DIR", t.TempDir())

	img := ociTestImage(t, 10, v1.Config{})
	ref := pushOCITestImage(t, host, "cache/same", img)
	counter.trackImage(t, img)

	exportOCI(t, ref.Name())
	gotAfterFirst := counter.layerGets()
	if len(gotAfterFirst) == 0 {
		t.Fatal("first export did not fetch any layer blobs")
	}
	exportOCI(t, ref.Name())
	if got := counter.layerGets(); !reflect.DeepEqual(got, gotAfterFirst) {
		t.Fatalf("second export fetched layer blobs: got %v, want %v", got, gotAfterFirst)
	}
}

func TestOCIExportCachesSharedBaseLayer(t *testing.T) {
	server, counter, host := newOCITestRegistry(t)
	defer server.Close()
	t.Setenv("NAOKI_OCI_CACHE_DIR", t.TempDir())

	base := ociTestImage(t, 11, v1.Config{})
	first := ociImageWithExtraLayer(t, base, 12)
	second := ociImageWithExtraLayer(t, base, 13)
	firstRef := pushOCITestImage(t, host, "cache/first", first)
	secondRef := pushOCITestImage(t, host, "cache/second", second)
	counter.trackImage(t, first)
	counter.trackImage(t, second)
	baseDigest := ociFirstLayerDigest(t, base)

	exportOCI(t, firstRef.Name())
	baseGets := counter.layerGet(baseDigest)
	if baseGets == 0 {
		t.Fatal("first export did not fetch the base layer")
	}
	exportOCI(t, secondRef.Name())
	if got := counter.layerGet(baseDigest); got != baseGets {
		t.Fatalf("shared base layer GETs = %d, want %d", got, baseGets)
	}
}

func TestOCIExportEvictsOldLayersWithinBudget(t *testing.T) {
	server, _, host := newOCITestRegistry(t)
	defer server.Close()
	cacheDir := t.TempDir()
	t.Setenv("NAOKI_OCI_CACHE_DIR", cacheDir)
	t.Setenv("NAOKI_OCI_CACHE_MAX_BYTES", "1")

	first := ociTestImage(t, 14, v1.Config{})
	second := ociTestImage(t, 15, v1.Config{})
	firstRef := pushOCITestImage(t, host, "cache/evict-first", first)
	secondRef := pushOCITestImage(t, host, "cache/evict-second", second)

	exportOCI(t, firstRef.Name())
	firstPaths := ociLayerCachePaths(t, cacheDir, first)
	for _, path := range firstPaths {
		if _, err := os.Stat(path); err != nil {
			t.Fatalf("first cache file %s: %v", path, err)
		}
	}
	exportOCI(t, secondRef.Name())
	secondPaths := ociLayerCachePaths(t, cacheDir, second)
	for _, path := range secondPaths {
		if _, err := os.Stat(path); err != nil {
			t.Fatalf("second cache file %s: %v", path, err)
		}
	}
	for _, path := range firstPaths {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("first cache file %s should be evicted, err=%v", path, err)
		}
	}
	entries, err := listOCICacheEntries(cacheDir)
	if err != nil {
		t.Fatal(err)
	}
	var total int64
	for _, entry := range entries {
		total += entry.size
	}
	if total <= 1 {
		return
	}
	var secondSize int64
	for _, path := range secondPaths {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		secondSize += info.Size()
	}
	if total != secondSize {
		t.Fatalf("cache size = %d exceeds budget and contains more than the just-exported image (%d)", total, secondSize)
	}
}

func TestOCIExportCacheCanBeDisabled(t *testing.T) {
	server, _, host := newOCITestRegistry(t)
	defer server.Close()
	cacheDir := filepath.Join(t.TempDir(), "cache")
	t.Setenv("NAOKI_OCI_CACHE_DIR", "off")

	ref := pushOCITestImage(t, host, "cache/off", ociTestImage(t, 16, v1.Config{}))
	exportOCI(t, ref.Name())
	if _, err := os.Stat(cacheDir); !os.IsNotExist(err) {
		t.Fatalf("disabled cache wrote %s: %v", cacheDir, err)
	}
}

func TestOCIExportMatchesWithoutCache(t *testing.T) {
	server, _, host := newOCITestRegistry(t)
	defer server.Close()
	ref := pushOCITestImage(t, host, "cache/content", ociTestImage(t, 17, v1.Config{}))

	t.Setenv("NAOKI_OCI_CACHE_DIR", "off")
	withoutCache := exportOCI(t, ref.Name())
	t.Setenv("NAOKI_OCI_CACHE_DIR", t.TempDir())
	withCache := exportOCI(t, ref.Name())
	if !bytes.Equal(withCache, withoutCache) {
		t.Fatal("cached export differs from uncached export")
	}
}

func TestOCIRejectsImageForAnotherArchitecture(t *testing.T) {
	server, _, host := newOCITestRegistry(t)
	defer server.Close()

	otherArchitecture := "amd64"
	if runtime.GOARCH == "amd64" {
		otherArchitecture = "arm64"
	}
	img := ociTestImage(t, 18, v1.Config{})
	config, err := img.ConfigFile()
	if err != nil {
		t.Fatal(err)
	}
	config.Architecture = otherArchitecture
	img, err = mutate.ConfigFile(img, config)
	if err != nil {
		t.Fatal(err)
	}
	ref := pushOCITestImage(t, host, "cache/foreign-architecture", img)

	var stdout, stderr bytes.Buffer
	if code := runOCIWithIO(context.Background(), []string{"config-digest", ref.Name()}, &stdout, &stderr); code != 1 {
		t.Fatalf("code=%d stderr=%s", code, stderr.String())
	}
	want := "image is linux/" + otherArchitecture + ", node is linux/" + runtime.GOARCH
	if !strings.Contains(stderr.String(), want) {
		t.Fatalf("stderr=%q, want %q", stderr.String(), want)
	}
}

func TestOCIDigestMetadataAnswersWithoutRegistry(t *testing.T) {
	server, counter, host := newOCITestRegistry(t)
	defer server.Close()
	cacheDir := t.TempDir()
	t.Setenv("NAOKI_OCI_CACHE_DIR", cacheDir)
	config := v1.Config{
		Entrypoint: []string{"/bin/sh", "-c"},
		Cmd:        []string{"echo hi"},
		WorkingDir: "/app",
		Env:        []string{"A=1", "B=two"},
	}
	img := ociTestImage(t, 19, config)
	tagRef := pushOCITestImage(t, host, "cache/metadata", img)
	digestRef := ociDigestReference(t, tagRef, img)

	firstCode, firstDigest, firstStderr := runOCICommand(digestRef.Name(), "config-digest")
	if firstCode != 0 {
		t.Fatalf("first config-digest: code=%d stderr=%s", firstCode, firstStderr)
	}
	metadataPath := ociMetadataPath(cacheDir, digestRef)
	info, err := os.Stat(metadataPath)
	if err != nil {
		t.Fatalf("metadata file: %v", err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("metadata mode = %o, want 600", info.Mode().Perm())
	}

	counter.failAllRequests()
	code, digest, stderr := runOCICommand(digestRef.Name(), "config-digest")
	if code != 0 {
		t.Fatalf("cached config-digest: code=%d stderr=%s", code, stderr)
	}
	if digest != firstDigest {
		t.Fatalf("cached config digest=%q, want %q", digest, firstDigest)
	}
	code, startConfig, stderr := runOCICommand(digestRef.Name(), "start-config")
	if code != 0 {
		t.Fatalf("cached start-config: code=%d stderr=%s", code, stderr)
	}
	const wantStartConfig = "/bin/sh\n-c\n---\necho hi\n---\n/app\n---\nA=1\nB=two\n"
	if startConfig != wantStartConfig {
		t.Fatalf("cached start config=%q, want %q", startConfig, wantStartConfig)
	}
	code, _, _ = runOCICommand(tagRef.Name(), "config-digest")
	if code != 1 {
		t.Fatalf("tag config-digest code=%d, want 1 after registry failure", code)
	}
}

func TestOCICorruptDigestMetadataIsCacheMiss(t *testing.T) {
	server, _, host := newOCITestRegistry(t)
	defer server.Close()
	cacheDir := t.TempDir()
	t.Setenv("NAOKI_OCI_CACHE_DIR", cacheDir)
	img := ociTestImage(t, 20, v1.Config{})
	tagRef := pushOCITestImage(t, host, "cache/corrupt-metadata", img)
	digestRef := ociDigestReference(t, tagRef, img)
	path := ociMetadataPath(cacheDir, digestRef)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("not json"), 0o600); err != nil {
		t.Fatal(err)
	}

	code, _, stderr := runOCICommand(digestRef.Name(), "config-digest")
	if code != 0 {
		t.Fatalf("config-digest after corrupt metadata: code=%d stderr=%s", code, stderr)
	}
	if _, found := readOCIMetadata(cacheDir, digestRef); !found {
		t.Fatal("corrupt metadata was not replaced after resolving the image")
	}
}

func TestOCIDigestMetadataCanBeDisabled(t *testing.T) {
	server, _, host := newOCITestRegistry(t)
	defer server.Close()
	cacheDir := filepath.Join(t.TempDir(), "cache")
	t.Setenv("NAOKI_OCI_CACHE_DIR", "off")
	img := ociTestImage(t, 21, v1.Config{})
	tagRef := pushOCITestImage(t, host, "cache/metadata-off", img)
	digestRef := ociDigestReference(t, tagRef, img)

	code, _, stderr := runOCICommand(digestRef.Name(), "config-digest")
	if code != 0 {
		t.Fatalf("config-digest with cache disabled: code=%d stderr=%s", code, stderr)
	}
	if _, err := os.Stat(ociMetadataPath(cacheDir, digestRef)); !os.IsNotExist(err) {
		t.Fatalf("disabled metadata cache wrote %s: %v", cacheDir, err)
	}
}

type ociBlobCounter struct {
	handler http.Handler

	mu      sync.Mutex
	tracked map[string]struct{}
	gets    map[string]int
	failAll bool
}

func newOCITestRegistry(t *testing.T) (*httptest.Server, *ociBlobCounter, string) {
	t.Helper()
	counter := &ociBlobCounter{
		handler: registry.New(),
		tracked: make(map[string]struct{}),
		gets:    make(map[string]int),
	}
	server := httptest.NewServer(counter)
	host := strings.TrimPrefix(server.URL, "http://")
	t.Setenv("NAOKI_OCI_INSECURE_REGISTRIES", host)
	return server, counter, host
}

func (c *ociBlobCounter) ServeHTTP(writer http.ResponseWriter, request *http.Request) {
	c.mu.Lock()
	failAll := c.failAll
	c.mu.Unlock()
	if failAll {
		http.Error(writer, "registry stopped", http.StatusServiceUnavailable)
		return
	}
	if request.Method == http.MethodGet && strings.Contains(request.URL.Path, "/blobs/") {
		digest := filepath.Base(request.URL.Path)
		c.mu.Lock()
		if _, ok := c.tracked[digest]; ok {
			c.gets[digest]++
		}
		c.mu.Unlock()
	}
	c.handler.ServeHTTP(writer, request)
}

func (c *ociBlobCounter) trackImage(t *testing.T, img v1.Image) {
	t.Helper()
	layers, err := img.Layers()
	if err != nil {
		t.Fatal(err)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, layer := range layers {
		digest, err := layer.Digest()
		if err != nil {
			t.Fatal(err)
		}
		c.tracked[digest.String()] = struct{}{}
	}
}

func (c *ociBlobCounter) layerGets() map[string]int {
	c.mu.Lock()
	defer c.mu.Unlock()
	got := make(map[string]int, len(c.gets))
	for digest, count := range c.gets {
		got[digest] = count
	}
	return got
}

func (c *ociBlobCounter) layerGet(digest string) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.gets[digest]
}

func (c *ociBlobCounter) failAllRequests() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.failAll = true
}

func pushOCITestImage(t *testing.T, host, repository string, img v1.Image) name.Reference {
	t.Helper()
	ref, err := name.ParseReference(host+"/test/"+repository+":latest", name.Insecure)
	if err != nil {
		t.Fatal(err)
	}
	if err := remote.Write(ref, img); err != nil {
		t.Fatalf("push image: %v", err)
	}
	return ref
}

func exportOCI(t *testing.T, image string) []byte {
	t.Helper()
	var stdout, stderr bytes.Buffer
	if code := runOCIWithIO(context.Background(), []string{"export", image}, &stdout, &stderr); code != 0 {
		t.Fatalf("export %s: code=%d stderr=%s", image, code, stderr.String())
	}
	return stdout.Bytes()
}

func runOCICommand(image, command string) (int, string, string) {
	var stdout, stderr bytes.Buffer
	code := runOCIWithIO(context.Background(), []string{command, image}, &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

func ociDigestReference(t *testing.T, tagRef name.Reference, img v1.Image) name.Digest {
	t.Helper()
	digest, err := img.Digest()
	if err != nil {
		t.Fatal(err)
	}
	return tagRef.Context().Digest(digest.String())
}

func ociImageWithExtraLayer(t *testing.T, base v1.Image, seed int64) v1.Image {
	t.Helper()
	layer, err := random.Layer(64, types.DockerLayer, random.WithSource(rand.NewSource(seed)))
	if err != nil {
		t.Fatal(err)
	}
	img, err := mutate.AppendLayers(base, layer)
	if err != nil {
		t.Fatal(err)
	}
	return img
}

func ociFirstLayerDigest(t *testing.T, img v1.Image) string {
	t.Helper()
	layers, err := img.Layers()
	if err != nil {
		t.Fatal(err)
	}
	digest, err := layers[0].Digest()
	if err != nil {
		t.Fatal(err)
	}
	return digest.String()
}

func ociLayerCachePaths(t *testing.T, dir string, img v1.Image) []string {
	t.Helper()
	layers, err := img.Layers()
	if err != nil {
		t.Fatal(err)
	}
	paths := make([]string, 0, len(layers))
	for _, layer := range layers {
		diffID, err := layer.DiffID()
		if err != nil {
			t.Fatal(err)
		}
		paths = append(paths, ociCacheFilePath(dir, diffID.String()))
	}
	return paths
}
