package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/tarball"
	"naokiagents/services/ecosystem"
)

func writeTestFile(t *testing.T, path, contents string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(contents), mode); err != nil {
		t.Fatal(err)
	}
}

func TestRuntimeFileConfinesParentsAndReplacesFinalLinks(t *testing.T) {
	for _, component := range []string{"usr", "usr/local", "usr/local/lib", "usr/local/lib/naoki", "usr/local/lib/naoki/runtime.env"} {
		t.Run(component, func(t *testing.T) {
			dir, outside := t.TempDir(), t.TempDir()
			sentinel := filepath.Join(outside, "sentinel")
			writeTestFile(t, sentinel, "unchanged", 0o644)
			link := filepath.Join(dir, component)
			if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
				t.Fatal(err)
			}
			dest := outside
			final := strings.HasSuffix(component, "runtime.env")
			if final {
				dest = sentinel
			}
			if err := os.Symlink(dest, link); err != nil {
				t.Fatal(err)
			}
			root, err := os.OpenRoot(dir)
			if err != nil {
				t.Fatal(err)
			}
			defer root.Close()
			err = replaceRootFile(root, "usr/local/lib/naoki/runtime.env", []byte("safe"), 0o600)
			if final && err != nil {
				t.Fatal(err)
			}
			data, err := os.ReadFile(sentinel)
			if err != nil || string(data) != "unchanged" {
				t.Fatalf("outside file changed: %q, %v", data, err)
			}
			entries, err := os.ReadDir(outside)
			if err != nil || len(entries) != 1 {
				t.Fatalf("outside directory changed: %v, %v", entries, err)
			}
			if final {
				info, err := os.Stat(link)
				if err != nil || info.Mode().Perm() != 0o600 {
					t.Fatalf("runtime file permissions: %v, %v", info, err)
				}
			}
		})
	}
	t.Run("hardlink", func(t *testing.T) {
		dir := t.TempDir()
		sentinel := filepath.Join(dir, "sentinel")
		writeTestFile(t, sentinel, "unchanged", 0o644)
		if err := os.Link(sentinel, filepath.Join(dir, "runtime.env")); err != nil {
			t.Fatal(err)
		}
		root, err := os.OpenRoot(dir)
		if err != nil {
			t.Fatal(err)
		}
		defer root.Close()
		if err := replaceRootFile(root, "runtime.env", []byte("safe"), 0o600); err != nil {
			t.Fatal(err)
		}
		data, _ := os.ReadFile(sentinel)
		if string(data) != "unchanged" {
			t.Fatal("hardlink target changed")
		}
	})
}

func TestRootfsContractConfinesImagePaths(t *testing.T) {
	for _, component := range []string{"tmp", "var", "usr", "sbin", "etc"} {
		t.Run(component, func(t *testing.T) {
			target, overlay, outside := t.TempDir(), t.TempDir(), t.TempDir()
			writeTestFile(t, filepath.Join(target, "bin/sh"), "shell", 0o755)
			writeTestFile(t, filepath.Join(overlay, "usr/local/bin/nkpod"), "agent", 0o755)
			writeTestFile(t, filepath.Join(overlay, "usr/local/lib/naoki/init"), "init", 0o755)
			for _, path := range []string{"tmp", "var/tmp", "sbin"} {
				if err := os.MkdirAll(filepath.Join(overlay, path), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			if err := os.Symlink("/usr/local/lib/naoki/init", filepath.Join(overlay, "sbin/init")); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(outside, filepath.Join(target, component)); err != nil {
				t.Fatal(err)
			}
			before, _ := os.Stat(outside)
			// A guest-absolute link may be rebased inside the guest or rejected.
			// Neither outcome may access the host target.
			_ = applyRootfsContract(target, overlay)
			after, _ := os.Stat(outside)
			entries, _ := os.ReadDir(outside)
			if len(entries) != 0 || before.Mode() != after.Mode() {
				t.Fatal("outside directory modified")
			}
		})
	}
}

func TestRootfsContractPreservesGuestSymlinkLayouts(t *testing.T) {
	target, overlay := t.TempDir(), t.TempDir()
	writeTestFile(t, filepath.Join(target, "usr/bin/busybox"), "shell", 0o755)
	writeTestFile(t, filepath.Join(target, "usr/local/lib/naoki/runtime.env"), "old", 0o644)
	writeTestFile(t, filepath.Join(overlay, "usr/local/bin/nkpod"), "agent", 0o755)
	writeTestFile(t, filepath.Join(overlay, "usr/local/lib/naoki/init"), "init", 0o755)
	for _, dir := range []string{"sbin", "tmp", "var/tmp"} {
		if err := os.MkdirAll(filepath.Join(overlay, dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for name, link := range map[string]string{
		"bin":        "usr/bin",
		"sbin":       "/usr/sbin",
		"usr/bin/sh": "/usr/bin/busybox",
	} {
		if err := os.Symlink(link, filepath.Join(target, name)); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink("/usr/local/lib/naoki/init", filepath.Join(overlay, "sbin/init")); err != nil {
		t.Fatal(err)
	}
	// Replacing a platform destination must not block opening a device/FIFO.
	if err := os.MkdirAll(filepath.Join(target, "usr/local/bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mkfifo(filepath.Join(target, "usr/local/bin/nkpod"), 0o600); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := applyRootfsContract(target, overlay); err != nil {
			t.Fatal(err)
		}
	}
	if got, err := os.Readlink(filepath.Join(target, "usr/sbin/init")); err != nil || got != "/usr/local/lib/naoki/init" {
		t.Fatalf("init link: %q, %v", got, err)
	}
	if _, err := os.Stat(filepath.Join(target, "usr/local/lib/naoki/runtime.env")); !os.IsNotExist(err) {
		t.Fatal("old runtime environment retained")
	}
	info, err := os.Stat(filepath.Join(target, "tmp"))
	if err != nil || info.Mode()&os.ModeSticky == 0 {
		t.Fatalf("tmp permissions: %v, %v", info, err)
	}
}

func TestRuntimeEnvironmentIsLiteralShellData(t *testing.T) {
	dir := t.TempDir()
	marker := filepath.Join(dir, "unexpected")
	value := "spaces ' quotes \" $HOME\n$(touch " + shellQuote(marker) + ") `false` ; \\ end"
	data, err := runtimeEnvContents([]string{"VALUE"}, map[string]string{"VALUE": value})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "runtime.env")
	writeTestFile(t, path, string(data), 0o600)
	cmd := exec.Command("sh", "-c", `. "$1"; printf '%s' "$VALUE"`, "sh", path)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil || string(out) != value {
		t.Fatalf("roundtrip: %q, %v", out, err)
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatal("environment value was executed")
	}
	for _, key := range []string{"", "1BAD", "BAD-NAME", "A;false", "A\nB"} {
		if _, err := runtimeEnvContents([]string{key}, map[string]string{key: "x"}); err == nil {
			t.Fatalf("accepted name %q", key)
		}
	}
}

type claimedLayer struct {
	v1.Layer
	digest, diffID v1.Hash
}

func (l claimedLayer) Digest() (v1.Hash, error) { return l.digest, nil }
func (l claimedLayer) DiffID() (v1.Hash, error) { return l.diffID, nil }

func TestOCICacheRejectsUnverifiedLayerBytes(t *testing.T) {
	data := ociBuildTestTar(t)
	layer, err := tarball.LayerFromOpener(func() (io.ReadCloser, error) {
		return io.NopCloser(bytes.NewReader(data)), nil
	})
	if err != nil {
		t.Fatal(err)
	}
	digest, _ := layer.Digest()
	diffID, _ := layer.DiffID()
	wrong, _ := v1.NewHash("sha256:" + strings.Repeat("0", 64))
	for _, compressed := range []bool{false, true} {
		t.Run(fmt.Sprint(compressed), func(t *testing.T) {
			c := newAtomicFilesystemCache(t.TempDir())
			claim := claimedLayer{Layer: layer, digest: digest, diffID: diffID}
			if compressed {
				claim.digest = wrong
			} else {
				claim.diffID = wrong
			}
			cached, err := c.Put(claim)
			if err != nil {
				t.Fatal(err)
			}
			var reader io.ReadCloser
			if compressed {
				reader, err = cached.Compressed()
			} else {
				reader, err = cached.Uncompressed()
			}
			if reader != nil {
				reader.Close()
			}
			if err == nil {
				t.Fatal("unverified stream exposed to caller")
			}
			entries, _ := os.ReadDir(c.dir)
			if len(entries) != 0 {
				t.Fatal("invalid layer left cache files behind")
			}
		})
	}
	t.Run("existing corrupt cache", func(t *testing.T) {
		c := newAtomicFilesystemCache(t.TempDir())
		writeTestFile(t, ociCacheFilePath(c.dir, diffID.String()), "corrupt", 0o600)
		if _, err := c.Get(diffID); err == nil {
			t.Fatal("corrupt existing layer accepted")
		}
	})
	t.Run("compressed key is not a DiffID", func(t *testing.T) {
		c := newAtomicFilesystemCache(t.TempDir())
		cached, err := c.Put(layer)
		if err != nil {
			t.Fatal(err)
		}
		reader, err := cached.Compressed()
		if err != nil {
			t.Fatal(err)
		}
		reader.Close()
		hit, err := c.Get(digest)
		if err != nil {
			t.Fatal(err)
		}
		if reader, err := hit.Uncompressed(); err == nil {
			reader.Close()
			t.Fatal("compressed cache key accepted as an uncompressed DiffID")
		}
		reader, err = hit.Compressed()
		if err != nil {
			t.Fatalf("valid compressed cache hit rejected: %v", err)
		}
		reader.Close()
	})
}

func directPodClientForTest(t *testing.T, endpoint string) {
	t.Helper()
	old := podControlClient
	client := *old
	transport := old.Transport.(*http.Transport).Clone()
	dial := transport.DialContext
	transport.DialContext = func(ctx context.Context, network, address string) (net.Conn, error) {
		if address == "127.0.0.1:9090" {
			address = strings.TrimPrefix(endpoint, "http://")
		}
		return dial(ctx, network, address)
	}
	client.Transport = transport
	podControlClient = &client
	t.Cleanup(func() {
		transport.CloseIdleConnections()
		podControlClient = old
	})
}

func TestGuestControlRejectsRedirects(t *testing.T) {
	for _, status := range []int{301, 302, 303, 307, 308} {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			calls := make(chan struct{}, 10)
			target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls <- struct{}{}
				fmt.Fprint(w, `{}`)
			}))
			defer target.Close()
			guest := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				http.Redirect(w, r, target.URL+r.URL.Path, status)
			}))
			defer guest.Close()
			directPodClientForTest(t, guest.URL)
			if _, err := podExec(context.Background(), &vm{podIP: "127.0.0.1"}, ecosystem.WirePodExecRequest{}); err == nil {
				t.Fatal("exec accepted redirect")
			}
			if _, _, err := podTool(context.Background(), &vm{podIP: "127.0.0.1"}, "read", nil); err == nil {
				t.Fatal("tool accepted redirect")
			}
			ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
			defer cancel()
			if err := waitNkpod(ctx, &vm{podIP: "127.0.0.1"}); err == nil {
				t.Fatal("health accepted redirect")
			}
			if len(calls) != 0 {
				t.Fatal("redirect target contacted")
			}
		})
	}
	if podControlClient.Transport.(*http.Transport).Proxy != nil {
		t.Fatal("control transport permits ambient proxies")
	}
}

func TestGuestResponseLimit(t *testing.T) {
	guest := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		block := strings.Repeat("x", 64<<10)
		for n := 0; n <= maxPodResponseBytes; n += len(block) {
			if _, err := io.WriteString(w, block); err != nil {
				return
			}
		}
	}))
	defer guest.Close()
	directPodClientForTest(t, guest.URL)
	if _, _, err := podTool(context.Background(), &vm{podIP: "127.0.0.1"}, "read", nil); err == nil {
		t.Fatal("unbounded response accepted")
	}
}

func TestScriptOutputIsBounded(t *testing.T) {
	b := &tailBuffer{limit: 32}
	for _, data := range []string{"first", strings.Repeat("x", 1000), "tail"} {
		if n, err := io.WriteString(b, data); err != nil || n != len(data) {
			t.Fatalf("write: %d, %v", n, err)
		}
		if len(b.data) > 32 || cap(b.data) > 64 {
			t.Fatal("buffer grew beyond limit")
		}
	}
	if string(b.data) != strings.Repeat("x", 28)+"tail" {
		t.Fatalf("tail = %q", b.data)
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "verbose.sh")
	writeTestFile(t, path, "printf '%1000000s' x; printf 'last-line'; exit 1\n", 0o755)
	err := runScript(context.Background(), path)
	if err == nil || len(err.Error()) > 9000 || !strings.HasSuffix(err.Error(), "last-line") {
		t.Fatalf("unexpected diagnostics: %v", err)
	}
}

func TestProvisionRejectsUnsafeIdentifiersAndControlPortsBeforeBoot(t *testing.T) {
	oldDataDir := dataDir
	dataDir = t.TempDir()
	t.Cleanup(func() { dataDir = oldDataDir })
	booted := false
	s := &server{
		projects: map[string]*project{"test": {jobID: "test", vms: map[string]*vm{}}},
		bootEnvironment: func(context.Context, *project, ecosystem.WireUnitSpec) (ecosystem.WireUnit, error) {
			booted = true
			return ecosystem.WireUnit{}, fmt.Errorf("unexpected boot")
		},
	}
	for _, body := range []string{
		`{"environments":[{"name":"..","image":"base"}]}`,
		`{"environments":[{"name":"a/b","image":"base"}]}`,
		`{"environments":[{"name":"agent","image":"base","ports":[{"port":9090}]}]}`,
		`{"environments":[{"name":"agent","image":"base","ports":[{"port":65536}]}]}`,
	} {
		r := httptest.NewRequest("POST", "/v1/projects/test/environments", strings.NewReader(body))
		w := httptest.NewRecorder()
		s.routes().ServeHTTP(w, r)
		if w.Code != http.StatusBadRequest || booted {
			t.Fatalf("invalid input reached provisioning: %d %s", w.Code, w.Body)
		}
	}
	ids := []string{".", "..", "a/b", "a-b", "a:b", "a@b", "", " "}
	seen := map[string]bool{}
	for _, id := range ids {
		safe := sanitizeID(id)
		if safe == "." || safe == ".." || filepath.Base(safe) != safe || seen[safe] {
			t.Fatalf("unsafe or colliding directory %q for %q", safe, id)
		}
		seen[safe] = true
	}
	if sanitizeID("job-123") != "job-123" {
		t.Fatal("valid existing directory changed")
	}
	if got := containerPortsFromReq(ecosystem.WireUnitSpec{}); !reflect.DeepEqual(got, []int{8022}) {
		t.Fatal("default application port changed")
	}
	bin := t.TempDir()
	for _, name := range []string{"fuser", "socat"} {
		writeTestFile(t, filepath.Join(bin, name), "#!/bin/sh\nexit 0\n", 0o755)
	}
	t.Setenv("PATH", bin)
	cmd, err := startPortForward(18000, "127.0.0.1", nkpodPort)
	if cmd != nil {
		stopPortForward(18000, cmd)
	}
	if err == nil {
		t.Fatal("control port forwarding accepted")
	}
}
