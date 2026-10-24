package main

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	mathrand "math/rand"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/go-containerregistry/pkg/v1"
	"naokiagents/services/ecosystem"
)

// Exercise net/http's real transport without opening a sandbox-blocked socket.
func fakeExportAgent(t *testing.T, header http.Header, body []byte, beforeBody func()) {
	t.Helper()
	old := podControlClient
	t.Cleanup(func() { podControlClient = old })
	transport := old.Transport.(*http.Transport).Clone()
	transport.DisableCompression = false // controlClient must enforce it too.
	transport.DialContext = func(context.Context, string, string) (net.Conn, error) {
		host, guest := net.Pipe()
		go func() {
			defer guest.Close()
			req, err := http.ReadRequest(bufio.NewReader(guest))
			if err != nil {
				t.Error(err)
				return
			}
			if req.URL.Path != "/export" || req.Header.Get("Accept-Encoding") != "identity" {
				t.Errorf("export request: %v", req)
			}
			req.Body.Close()
			if beforeBody != nil {
				beforeBody()
			}
			resp := &http.Response{StatusCode: 200, ProtoMajor: 1, ProtoMinor: 1, Header: header, ContentLength: int64(len(body)), Body: io.NopCloser(bytes.NewReader(body))}
			_ = resp.Write(guest)
		}()
		return host, nil
	}
	podControlClient = &http.Client{Transport: transport, CheckRedirect: old.CheckRedirect}
}

func exportFixture(t *testing.T) (*server, *project, string, string) {
	t.Helper()
	isolateLimits(t)
	s := limitsServer()
	p := &project{}
	root := filepath.Join(t.TempDir(), "root")
	if err := os.WriteFile(root, bytes.Repeat([]byte("root"), 256<<10), 0600); err != nil {
		t.Fatal(err)
	}
	s.reservations = map[*project]map[string]resourceCommitment{p: {}}
	return s, p, root, filepath.Join(t.TempDir(), "layout")
}

func TestGuestExportRejectsHTTPEncoding(t *testing.T) {
	var compressed bytes.Buffer
	zw := gzip.NewWriter(&compressed)
	_, _ = zw.Write(bytes.Repeat([]byte("host must not inflate this"), 1<<16))
	_ = zw.Close()
	for _, tc := range []struct {
		name   string
		header http.Header
		want   string
	}{
		{"gzip", http.Header{"Content-Type": {"application/x-tar"}, "Content-Encoding": {"gzip"}}, "Content-Encoding"},
		{"empty-encoding", http.Header{"Content-Type": {"application/x-tar"}, "Content-Encoding": {""}}, "Content-Encoding"},
		{"wrong-type", http.Header{"Content-Type": {"application/gzip"}}, "Content-Type"},
		{"missing-type", http.Header{}, "Content-Type"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, p, root, out := exportFixture(t)
			fakeExportAgent(t, tc.header, compressed.Bytes(), nil)
			client := (&vm{}).controlClient()
			if !client.Transport.(*http.Transport).DisableCompression {
				t.Fatal("transparent inflation enabled")
			}
			ctx, cancel := context.WithTimeout(context.Background(), time.Second)
			defer cancel()
			_, err := s.exportGuestImage(ctx, p, &vm{}, root, out, nil)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatal(err)
			}
			if _, err := os.Stat(out); !os.IsNotExist(err) {
				t.Fatal("rejected response left blobs", err)
			}
		})
	}
	// Gzip magic without an encoding header remains opaque raw bytes.
	s, p, root, out := exportFixture(t)
	fakeExportAgent(t, http.Header{"Content-Type": {"application/x-tar"}}, compressed.Bytes(), nil)
	if _, err := s.exportGuestImage(context.Background(), p, &vm{}, root, out, nil); err != nil {
		t.Fatal(err)
	}
	image, err := singleOCILayoutImage(out)
	if err != nil {
		t.Fatal(err)
	}
	config, err := image.ConfigFile()
	if err != nil {
		t.Fatal(err)
	}
	want, _, err := v1.SHA256(bytes.NewReader(compressed.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	if config.RootFS.DiffIDs[0] != want {
		t.Fatal("host inflated opaque gzip body")
	}
}

func TestGuestExportCapsAndHeadroom(t *testing.T) {
	for _, stage := range []string{"before", "during", "inodes", "chunk", "root-growth", "cap"} {
		t.Run(stage, func(t *testing.T) {
			s, p, root, out := exportFixture(t)
			calls := 0
			s.statFilesystem = func(string) (nodeFilesystem, error) {
				calls++
				fs, _ := fakeNodeFilesystem("")
				if stage == "before" || (stage == "during" && calls >= 4) {
					fs.free = fs.total / 10
				}
				if stage == "inodes" && calls >= 4 {
					fs.freeInodes = 1
				}
				if stage == "chunk" {
					// Room for the request itself but not for one more chunk.
					fs.free = fs.total - percent(fs.total, 80) + 128<<10
				}
				return fs, nil
			}
			switch stage {
			case "cap":
				t.Setenv("NAOKI_NODE_BUILD_MAX_BYTES", "100")
			case "root-growth":
				t.Setenv("NAOKI_NODE_BUILD_MAX_BYTES", strconv.Itoa(3<<20))
			}
			body := bytes.Repeat([]byte("x"), 1<<20)
			if stage == "chunk" {
				// Admission now guards compressed output, so make a chunk that
				// still exceeds headroom after compression (same rejection seam).
				_, _ = mathrand.New(mathrand.NewSource(1)).Read(body)
			}
			fakeExportAgent(t, http.Header{"Content-Type": {"application/x-tar"}}, body, func() {
				if stage == "root-growth" {
					if err := os.WriteFile(root, bytes.Repeat([]byte("x"), 4<<20), 0600); err != nil {
						t.Error(err)
					}
				}
			})
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			if _, err := s.exportGuestImage(ctx, p, &vm{}, root, out, nil); err == nil {
				t.Fatal("export accepted", stage)
			}
			if _, err := os.Stat(out); !os.IsNotExist(err) {
				t.Fatal("partial export survived", err)
			}
			if (stage == "during" || stage == "inodes") && calls < 4 {
				t.Fatal("stream guard never exercised")
			}
		})
	}
}

// The export may be far larger than the root's allocated blocks: sparse files
// stream at their full size, and a guest may still be flushing when the host
// asks. Neither is a reason to fail; only the node budget and the build limit are.
func TestGuestExportLargerThanRootAllocation(t *testing.T) {
	s, p, root, out := exportFixture(t)
	if err := os.WriteFile(root, []byte("tiny"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Truncate(root, 1<<30); err != nil {
		t.Fatal(err)
	}
	body := make([]byte, 8<<20)
	if _, err := rand.Read(body); err != nil {
		t.Fatal(err)
	}
	fakeExportAgent(t, http.Header{"Content-Type": {"application/x-tar"}}, body, nil)
	if _, err := s.exportGuestImage(context.Background(), p, &vm{}, root, out, nil); err != nil {
		t.Fatal(err)
	}
}

func TestGuestImportAdmissionDigestAndLogicalReservation(t *testing.T) {
	isolateLimits(t)
	t.Setenv("NAOKI_GUEST_DISKS", "1")
	t.Setenv("NAOKI_GUEST_IMPORT_ROOT_MB", "8192")
	digest := "sha256:" + strings.Repeat("a", 64)
	old := resolveGuestImage
	t.Cleanup(func() { resolveGuestImage = old })
	resolveGuestImage = func(context.Context, string) (*guestImageSource, error) {
		return &guestImageSource{digest: digest}, nil
	}
	unit := ecosystem.WireUnitSpec{Name: "vm", Image: "registry/image:mutable", RootfsSizeMB: 32768}
	cost, err := admissionResources(context.Background(), unit)
	if err != nil || cost.rootfs != 16<<30 {
		t.Fatal(cost, err)
	}
	path := guestTemplateRootfsPath(digest)
	writeTestFile(t, path, strings.Repeat("allocated", 8192), 0600)
	allocated, err := allocatedFileBytes(path)
	if err != nil {
		t.Fatal(err)
	}
	cost, err = admissionResources(context.Background(), unit)
	if err != nil || cost.rootfs != allocated || allocated == 0 {
		t.Fatal(cost, allocated, err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	s := limitsServer()
	s.statFilesystem = func(string) (nodeFilesystem, error) {
		return nodeFilesystem{total: 20 << 30, free: 10 << 30, inodes: 1000, freeInodes: 1000}, nil
	}
	if err := s.reserveResources(&project{}, []ecosystem.WireUnitSpec{unit}); err == nil {
		t.Fatal("cold import admitted without logical capacity")
	}
	root := filepath.Join(t.TempDir(), "root")
	_, _, err = prepareGuestImage(context.Background(), unit.Image, root, 64, func(string) error { return nil }, func(n uint64) error {
		if n != 8<<30 {
			t.Errorf("logical bytes %d", n)
		}
		if _, err := os.Stat(root); !os.IsNotExist(err) {
			t.Error("reservation happened after disk creation")
		}
		return errors.New("capacity denied")
	})
	if err == nil || err.Error() != "capacity denied" {
		t.Fatal(err)
	}
}

func TestGuestCloneRejectsOversizedBeforeCopy(t *testing.T) {
	calls := guestTestCopyRunner(t)
	for _, size := range []int{-1, 32769} {
		if err := cloneGuestRootfs("missing", filepath.Join(t.TempDir(), "root"), size); err == nil || !strings.Contains(err.Error(), "32768") {
			t.Fatal(err)
		}
	}
	if calls.Load() != 0 {
		t.Fatal("copy before size validation")
	}
}

func TestGuestImportEarlyErrorFrame(t *testing.T) {
	for _, reason := range []string{"symlink escape", "../ traversal", "DiffID mismatch", "expanded byte limit", "disk full", strings.Repeat("bad\x1b\n", 200)} {
		t.Run(fmt.Sprintf("%.20s", reason), func(t *testing.T) {
			isolateLimits(t)
			host, guest := net.Pipe()
			defer host.Close()
			defer guest.Close()
			digest := v1.Hash{Algorithm: "sha256", Hex: strings.Repeat("a", 64)}
			cache := t.TempDir()
			writeTestFile(t, ociCacheFilePath(cache, digest.String()), strings.Repeat("x", 1<<20), 0600)
			session := &guestImportSession{cache: cache, source: &guestImageSource{manifest: &v1.Manifest{Layers: []v1.Descriptor{{Digest: digest, Size: 1 << 20}}}, config: v1.ConfigFile{RootFS: v1.RootFS{DiffIDs: []v1.Hash{digest}}}}, listener: &pipeImageListener{conn: host}, template: filepath.Join(t.TempDir(), "photo")}
			done := make(chan error, 1)
			go func() {
				if _, err := ecosystem.ReadGuestImageRecord(guest); err != nil {
					done <- err
					return
				}
				done <- ecosystem.WriteGuestImageRecord(guest, ecosystem.GuestImageRecord{Type: "error", Reason: reason})
			}()
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			err := session.serve(ctx, "unused")
			if err == nil || !strings.Contains(err.Error(), "guest import error (untrusted)") || !strings.Contains(err.Error(), ecosystem.GuestImageErrorReason(reason)) || len(err.Error()) > 600 {
				t.Fatal(err)
			}
			if err := <-done; err != nil {
				t.Fatal(err)
			}
			if _, err := os.Stat(session.template); !os.IsNotExist(err) {
				t.Fatal("failed import published photo")
			}
		})
	}
}
