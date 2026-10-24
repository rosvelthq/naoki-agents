package main

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/types"
	"naokiagents/services/ecosystem"
)

func TestGuestOpaqueExportAndConfig(t *testing.T) {
	raw := append([]byte{0x1f, 0x8b, 0x08, 0}, []byte("opaque bytes, not a valid gzip or tar")...)
	out := t.TempDir()
	spec := ecosystem.OCIStartSpec{Env: []string{"BASE=yes"}, Entrypoint: []string{"/entry"}, Cmd: []string{"old"}, WorkingDir: "/base", User: "123:456", ExposedPorts: map[string]struct{}{"80/tcp": {}}}
	t.Setenv("BUILD_SECRET", "never publish this")
	config := exportedGuestConfig(spec, []string{"new"})
	if _, err := buildGuestOCI(bytes.NewReader(raw), out, config, 1024); err != nil {
		t.Fatal(err)
	}
	img, err := singleOCILayoutImage(out)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := img.ConfigFile()
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(cfg.Config, config) {
		t.Fatal(cfg.Config)
	}
	if len(cfg.Config.Env) != 2 || strings.Contains(strings.Join(cfg.Config.Env, " "), "BUILD_SECRET") {
		t.Fatal(cfg.Config.Env)
	}
	if cfg.RootFS.DiffIDs[0].String() != fmt.Sprintf("sha256:%x", sha256.Sum256(raw)) {
		t.Fatal("wrong raw DiffID")
	}
	manifest, err := img.Manifest()
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(out, "blobs", "sha256", manifest.Layers[0].Digest.Hex))
	if err != nil {
		t.Fatal(err)
	}
	if manifest.Layers[0].Digest.String() != fmt.Sprintf("sha256:%x", sha256.Sum256(data)) {
		t.Fatal("compressed digest")
	}
	zr, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	got, err := io.ReadAll(zr)
	zr.Close()
	if err != nil || !bytes.Equal(got, raw) {
		t.Fatal(got, err)
	}
	if _, err := buildGuestOCI(bytes.NewReader(raw), t.TempDir(), config, int64(len(raw)-1)); err == nil {
		t.Fatal("missing export cap")
	}
	withPath := exportedGuestConfig(ecosystem.OCIStartSpec{Env: []string{"PATH=/custom"}}, nil)
	if !reflect.DeepEqual(withPath.Env, []string{"PATH=/custom"}) {
		t.Fatal(withPath.Env)
	}
}
func TestGuestOpaqueCache(t *testing.T) {
	data := []byte{0x1f, 0x8b, 0x08, 0, 1, 2, 3, 4}
	desc := v1.Descriptor{Digest: v1.Hash{Algorithm: "sha256", Hex: fmt.Sprintf("%x", sha256.Sum256(data))}, Size: int64(len(data)), MediaType: types.OCILayer}
	dir := t.TempDir()
	calls := 0
	open := func() (io.ReadCloser, error) { calls++; return io.NopCloser(bytes.NewReader(data)), nil }
	for i := 0; i < 2; i++ {
		if err := cacheGuestBlob(dir, desc, open); err != nil {
			t.Fatal(err)
		}
	}
	if calls != 1 {
		t.Fatal(calls)
	}
	got, err := os.ReadFile(ociCacheFilePath(dir, desc.Digest.String()))
	if err != nil || !bytes.Equal(got, data) {
		t.Fatal(got, err)
	}
	desc.Size--
	if err := cacheGuestBlob(t.TempDir(), desc, open); err == nil {
		t.Fatal("size mismatch accepted")
	}
}

func guestTestCopyRunner(t *testing.T) *atomic.Int32 {
	t.Helper()
	old := diskToolCommand
	t.Cleanup(func() { diskToolCommand = old })
	calls := &atomic.Int32{}
	diskToolCommand = func(ctx context.Context, name string, args ...string) *exec.Cmd {
		calls.Add(1)
		if name != "cp" || len(args) != 3 || args[0] != "--sparse=always" {
			t.Errorf("forbidden host disk command %s %v", name, args)
			return exec.CommandContext(ctx, "/usr/bin/false")
		}
		return exec.CommandContext(ctx, "/bin/cp", args[1], args[2])
	}
	return calls
}
func TestGuestPhotoAtomicPublication(t *testing.T) {
	isolateLimits(t)
	guestTestCopyRunner(t)
	source := filepath.Join(t.TempDir(), "root")
	os.WriteFile(source, []byte("opaque disk"), 0600)
	template := guestTemplateRootfsPath("sha256:" + strings.Repeat("1", 64))
	metadata := guestPhotoMetadata{Manifest: "sha256:" + strings.Repeat("1", 64), ImportRev: ecosystem.GuestImportRev, Arch: runtime.GOARCH, Start: ecosystem.OCIStartSpec{Cmd: []string{"/run"}}}
	original := diskToolCommand
	diskToolCommand = func(ctx context.Context, name string, args ...string) *exec.Cmd {
		if _, err := os.Stat(filepath.Dir(template)); !os.IsNotExist(err) {
			t.Error("partial photo visible", err)
		}
		return original(ctx, name, args...)
	}
	if err := publishGuestPhoto(source, template, metadata); err != nil {
		t.Fatal(err)
	}
	if err := validateGuestPhoto(template, metadata.Manifest); err != nil {
		t.Fatal(err)
	}
	spec, err := readTemplateStartSpec(template)
	if err != nil || !reflect.DeepEqual(spec.Cmd, metadata.Start.Cmd) {
		t.Fatal(spec, err)
	}
	diskToolCommand = func(ctx context.Context, _ string, _ ...string) *exec.Cmd {
		return exec.CommandContext(ctx, "/usr/bin/false")
	}
	missing := guestTemplateRootfsPath("sha256:" + strings.Repeat("2", 64))
	if err := publishGuestPhoto(source, missing, metadata); err == nil {
		t.Fatal("failed photo published")
	}
	if _, err := os.Stat(filepath.Dir(missing)); !os.IsNotExist(err) {
		t.Fatal(err)
	}
}

type pipeImageListener struct{ conn net.Conn }

func (l *pipeImageListener) Accept() (net.Conn, error) {
	if l.conn == nil {
		return nil, net.ErrClosed
	}
	c := l.conn
	l.conn = nil
	return c, nil
}
func (l *pipeImageListener) Close() error   { return nil }
func (l *pipeImageListener) Addr() net.Addr { return &net.UnixAddr{Name: "pipe", Net: "unix"} }

func TestGuestImportPhotoDedupeAndVerifyGuard(t *testing.T) {
	isolateLimits(t)
	t.Setenv("NAOKI_GUEST_IMPORT_ROOT_MB", "64")
	t.Setenv("NAOKI_OCI_CACHE_DIR", t.TempDir())
	calls := guestTestCopyRunner(t)
	layout := t.TempDir()
	if _, err := buildGuestOCI(strings.NewReader("opaque tar fixture"), layout, v1.Config{Cmd: []string{"/app"}}, 1024); err != nil {
		t.Fatal(err)
	}
	image, err := singleOCILayoutImage(layout)
	if err != nil {
		t.Fatal(err)
	}
	source, err := inspectGuestImage(image)
	if err != nil {
		t.Fatal(err)
	}
	oldResolve := resolveGuestImage
	t.Cleanup(func() { resolveGuestImage = oldResolve })
	resolveGuestImage = func(context.Context, string) (*guestImageSource, error) { return source, nil }

	networkLog := filepath.Join(t.TempDir(), "network.log")
	bin := t.TempDir()
	writeTestFile(t, filepath.Join(bin, "sudo"), "#!/bin/sh\nprintf '%s\\n' \"$*\" >> \"$TEST_NETWORK_LOG\"\n", 0755)
	t.Setenv("TEST_NETWORK_LOG", networkLog)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	if err := attachOwnedTapToBridge(context.Background(), "test-tap", "", 123); err != nil {
		t.Fatal(err)
	}
	assertIsolated := func() {
		t.Helper()
		raw, err := os.ReadFile(networkLog)
		if err != nil || strings.Contains(string(raw), " master ") || !strings.Contains(string(raw), "test-tap up") || !strings.Contains(string(raw), "nomaster") {
			t.Fatalf("import network %q: %v", raw, err)
		}
	}
	assertIsolated()
	root := filepath.Join(t.TempDir(), "root")
	session, spec, err := prepareGuestImage(context.Background(), "image-a", root, 64, func(string) error { t.Fatal("cold clone"); return nil })
	if err != nil {
		t.Fatal(err)
	}
	defer session.close()
	if !reflect.DeepEqual(spec.Cmd, []string{"/app"}) {
		t.Fatal(spec)
	}
	// Simulate the sparse root written by trusted init, without parsing any disk.
	os.Truncate(root, 4096)
	os.WriteFile(root, []byte("guest-owned photo"), 0600)
	cloneDone := make(chan error, 1)
	clone := filepath.Join(t.TempDir(), "clone")
	go func() {
		s, _, err := prepareGuestImage(context.Background(), "image-b", clone, 64, func(template string) error { return cloneGuestRootfs(template, clone, 64) })
		if s != nil {
			s.close()
			cloneDone <- errors.New("duplicate importer")
			return
		}
		cloneDone <- err
	}()
	select {
	case err := <-cloneDone:
		t.Fatal("waiter did not wait", err)
	case <-time.After(40 * time.Millisecond):
	}
	host, guest := net.Pipe()
	defer host.Close()
	defer guest.Close()
	session.listener = &pipeImageListener{conn: host}
	session.beforePhoto = func() error { assertIsolated(); return nil }
	guestDone := make(chan error, 1)
	go func() {
		for {
			rec, err := ecosystem.ReadGuestImageRecord(guest)
			if err != nil {
				guestDone <- err
				return
			}
			if rec.Type == "end" {
				break
			}
			if rec.Type != "layer" {
				guestDone <- fmt.Errorf("bad frame")
				return
			}
			if _, err := io.CopyN(io.Discard, guest, rec.Size); err != nil {
				guestDone <- err
				return
			}
		}
		if err := ecosystem.WriteGuestImageRecord(guest, ecosystem.GuestImageRecord{Type: "import-done", Bytes: -1, Files: -1}); err != nil {
			guestDone <- err
			return
		}
		rec, err := ecosystem.ReadGuestImageRecord(guest)
		if err == nil && rec.Type != "photo-taken" {
			err = fmt.Errorf("bad photo acknowledgement")
		}
		guestDone <- err
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := session.serveAndConnect(ctx, root, "test-tap", "project-bridge"); err != nil {
		t.Fatal(err)
	}
	rawNetwork, err := os.ReadFile(networkLog)
	if err != nil || !strings.HasSuffix(string(rawNetwork), "ip link set test-tap master project-bridge\n") {
		t.Fatalf("network never attached after photo: %q %v", rawNetwork, err)
	}
	if err := <-guestDone; err != nil {
		t.Fatal(err)
	}
	if err := <-cloneDone; err != nil {
		t.Fatal(err)
	}
	// VERIFY always clones the private photo, using the same sparse-only helper.
	if err := cloneGuestRootfs(root, filepath.Join(t.TempDir(), "verify"), 64); err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 3 {
		t.Fatal("expected photo, waiter clone, verify clone", calls.Load())
	}
}

func TestGuestImportSizing(t *testing.T) {
	t.Setenv("NAOKI_GUEST_IMPORT_ROOT_MB", "")
	if n, err := guestImportRootMB(4096); err != nil || n != 8192 {
		t.Fatal(n, err)
	}
	if n, err := guestImportRootMB(16384); err != nil || n != 8192 {
		t.Fatal(n, err)
	}
	t.Setenv("NAOKI_GUEST_IMPORT_ROOT_MB", "65536")
	if n, err := guestImportRootMB(64); err == nil {
		t.Fatal(n, err)
	}
	if _, err := guestImportRootMB(32769); err == nil {
		t.Fatal("oversized request accepted")
	}
}
func TestVMMExitFailsReadinessFast(t *testing.T) {
	cmd := exec.Command("/usr/bin/false")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	state := watchVMM(ctx, cmd.Process.Pid, cancel)
	defer stopFirecracker(cmd.Process.Pid)
	old := podControlClient
	t.Cleanup(func() { podControlClient = old })
	podControlClient = &http.Client{Transport: &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) { <-ctx.Done(); return nil, ctx.Err() }}}
	start := time.Now()
	err := waitNkpod(ctx, &vm{podIP: "127.0.0.1"})
	err = vmmBootError(state, err)
	if err == nil || !strings.Contains(err.Error(), "VMM exited") || time.Since(start) > 2*time.Second {
		t.Fatal(err, time.Since(start))
	}
}
func TestRootNetworkCommands(t *testing.T) {
	for _, bin := range []string{"ip", "iptables", "iptables-restore", "dnsmasq"} {
		name, args := rootNetworkCommand(0, "sudo", []string{bin, "arg"})
		if name != bin || !reflect.DeepEqual(args, []string{"arg"}) {
			t.Fatal(name, args)
		}
		name, args = rootNetworkCommand(501, "sudo", []string{bin, "arg"})
		if name != "sudo" || args[0] != bin {
			t.Fatal(name, args)
		}
	}
}
func TestGuestPhotoMetadataIsBounded(t *testing.T) {
	isolateLimits(t)
	template := guestTemplateRootfsPath("sha256:" + strings.Repeat("1", 64))
	os.MkdirAll(filepath.Dir(template), 0755)
	raw, _ := json.Marshal(strings.Repeat("x", ecosystem.BootSpecMaxBytes+1))
	os.WriteFile(filepath.Join(filepath.Dir(template), "metadata.json"), raw, 0600)
	if err := validateGuestPhoto(template, ""); err == nil {
		t.Fatal("metadata limit absent")
	}
}

func TestGuestImportFailurePublishesNothing(t *testing.T) {
	isolateLimits(t)
	guestTestCopyRunner(t)
	template := guestTemplateRootfsPath("sha256:" + strings.Repeat("3", 64))
	host, guest := net.Pipe()
	defer host.Close()
	defer guest.Close()
	session := &guestImportSession{source: &guestImageSource{manifest: &v1.Manifest{}}, template: template, listener: &pipeImageListener{conn: host}}
	defer session.close()
	done := make(chan struct{})
	go func() { defer close(done); ecosystem.ReadGuestImageRecord(guest); guest.Close() }()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := session.serve(ctx, "unused"); err == nil {
		t.Fatal("guest failure accepted")
	}
	<-done
	if _, err := os.Stat(filepath.Dir(template)); !os.IsNotExist(err) {
		t.Fatal("failed import published photo", err)
	}
}

type shortExportReads struct{ remaining int }

func (r *shortExportReads) Read(p []byte) (int, error) {
	if r.remaining == 0 {
		return 0, io.EOF
	}
	n := min(len(p), 127, r.remaining)
	for i := range p[:n] {
		p[i] = 'x'
	}
	r.remaining -= n
	return n, nil
}

type exportWriteSizes []int

func (w *exportWriteSizes) Write(p []byte) (int, error) { *w = append(*w, len(p)); return len(p), nil }
func TestGuestExportCoalescesShortReads(t *testing.T) {
	var writes exportWriteSizes
	n, err := copyGuestExport(&writes, &shortExportReads{remaining: (512 << 10) + 17})
	if err != nil || n != (512<<10)+17 || !reflect.DeepEqual(writes, exportWriteSizes{256 << 10, 256 << 10, 17}) {
		t.Fatal(n, writes, err)
	}
}
