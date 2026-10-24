//go:build linux || darwin

package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/klauspost/compress/zstd"
	"naokiagents/services/ecosystem"
)

func guestFuzzBudget(t *testing.T) func() {
	t.Helper()
	var before runtime.MemStats
	runtime.ReadMemStats(&before)
	start := time.Now()
	watchdog := time.AfterFunc(2*time.Second, func() { panic("fuzz input exceeded 2 seconds") })
	return func() {
		watchdog.Stop()
		var after runtime.MemStats
		runtime.ReadMemStats(&after)
		if elapsed := time.Since(start); elapsed > 2*time.Second {
			t.Errorf("input took %s, limit 2s", elapsed)
		}
		if allocated := after.TotalAlloc - before.TotalAlloc; allocated > 64<<20 {
			t.Errorf("input allocated %d bytes, limit %d", allocated, 64<<20)
		}
	}
}

// Like imageTar, but accepts testing.F so the on-disk tar bytes themselves are
// in the mutation corpus. The callback also uses imageTar for structured inputs.
func fuzzImageTar(t testing.TB, entries ...imageEntry) []byte {
	t.Helper()
	var out bytes.Buffer
	w := tar.NewWriter(&out)
	for _, entry := range entries {
		kind := entry.kind
		if kind == 0 {
			kind = tar.TypeReg
		}
		h := &tar.Header{Name: entry.name, Linkname: entry.link, Typeflag: kind, Mode: entry.mode, Uid: os.Getuid(), Gid: os.Getgid(), Format: tar.FormatPAX, PAXRecords: imagePAXXattrs(entry.attrs)}
		if kind == tar.TypeReg {
			h.Size = int64(len(entry.body))
		}
		if err := w.WriteHeader(h); err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(w, entry.body); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func FuzzGuestImageLayer(f *testing.F) {
	fixtures := [][]imageEntry{
		{{name: "one", body: "contents", mode: 0751}, {name: "two"}},
		{{name: "alias", kind: tar.TypeLink, link: "source"}, {name: "source", body: "linked"}},
		{{name: ".wh.gone"}, {name: "d/new", body: "upper"}, {name: "d/.wh..wh..opq"}},
		{{name: "etc", kind: tar.TypeSymlink, link: "/"}, {name: "etc/init", body: "escape"}},
		{{name: "a", kind: tar.TypeSymlink, link: "../../outside"}, {name: "a/escape", body: "escape"}},
		{{name: "/escape", body: "escape"}},
		{{name: "a/../escape", body: "escape"}},
		{{name: "a", kind: tar.TypeLink, link: "../sentinel"}},
		{{name: "a", kind: tar.TypeLink, link: "/outside"}},
		{{name: ".wh..."}},
		{{name: "device", kind: tar.TypeChar}, {name: "block", kind: tar.TypeBlock}, {name: "fifo", kind: tar.TypeFifo}},
		{{name: "setuid", mode: 06755, attrs: map[string]string{"security.capability": "caps", "user.test": "hello"}}},
		{{name: "big", body: strings.Repeat("a", 1<<16)}},
		{{name: strings.Repeat("d/", 80) + "file"}},
	}
	for _, entries := range fixtures {
		raw := fuzzImageTar(f, entries...)
		for _, codec := range []uint8{0, 3, 4} {
			f.Add(raw, codec, uint8(1))
		}
		var compressed bytes.Buffer
		gzipWriter := gzip.NewWriter(&compressed)
		if _, err := gzipWriter.Write(raw); err != nil {
			f.Fatal(err)
		}
		if err := gzipWriter.Close(); err != nil {
			f.Fatal(err)
		}
		f.Add(append([]byte(nil), compressed.Bytes()...), uint8(1), uint8(1))
		compressed.Reset()
		zstdWriter, err := zstd.NewWriter(&compressed, zstd.WithEncoderConcurrency(1))
		if err != nil {
			f.Fatal(err)
		}
		if _, err := zstdWriter.Write(raw); err != nil {
			f.Fatal(err)
		}
		if err := zstdWriter.Close(); err != nil {
			f.Fatal(err)
		}
		f.Add(append([]byte(nil), compressed.Bytes()...), uint8(2), uint8(1))
	}
	// Patch a PAX header size and checksum; tar.Writer refuses invalid names
	// and enormous metadata bodies, so these seeds must be built as wire bytes.
	raw := fuzzImageTar(f, imageEntry{name: "file", body: "x"})
	for _, size := range []int64{0, 4096, 4097, 0xffffffff} {
		header := append([]byte(nil), raw[:512]...)
		header[156] = tar.TypeXHeader
		copy(header[124:136], fmt.Sprintf("%011o\x00", size))
		fuzzTarChecksum(header)
		f.Add(header, uint8(0), uint8(0))
	}
	nul := append([]byte(nil), raw...)
	copy(nul[:100], "bad\x00/escape")
	fuzzTarChecksum(nul)
	f.Add(nul, uint8(0), uint8(0))
	f.Add(raw[:511], uint8(0), uint8(0))
	f.Add([]byte{0x1f, 0x8b, 8}, uint8(1), uint8(0))
	f.Add([]byte{0x28, 0xb5, 0x2f, 0xfd}, uint8(2), uint8(0))
	f.Add([]byte{}, uint8(0), uint8(0))
	// Structured mode keeps path and link mutations behind a valid tar checksum.
	for _, name := range []string{"file", "../escape", "/escape", "link/escape", "a\x00b"} {
		f.Add([]byte(name), uint8(3), uint8(0x80))
	}
	f.Fuzz(func(t *testing.T, data []byte, codec, limits uint8) {
		defer guestFuzzBudget(t)()
		im, parent := testImageImporter(t)
		dir := filepath.Join(parent, "root")
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
		root, err := os.OpenRoot(dir)
		if err != nil {
			t.Fatal(err)
		}
		defer root.Close()
		im.root = root
		sentinel := filepath.Join(parent, "sentinel")
		if err := os.WriteFile(sentinel, []byte("unchanged"), 0600); err != nil {
			t.Fatal(err)
		}
		sentinelInfo, err := os.Lstat(sentinel)
		if err != nil {
			t.Fatal(err)
		}
		applyTestLayer(t, im, "", imageEntry{name: "gone", body: "old"}, imageEntry{name: "d/old", body: "lower"})
		im.maxBytes = im.bytes + []int64{4096, 64 << 10, 1 << 20}[int(limits)%3]
		im.maxFiles = im.files + []int64{1, 8, 64}[int(limits)%3]
		im.maxFileBytes = []int64{512, 4096, 32 << 10}[int(limits)%3]
		if limits&0x80 != 0 {
			// Some mutated names cannot be represented by tar.Writer at all.
			// Raw-tar mode still exercises malformed wire encodings.
			probe := tar.NewWriter(io.Discard)
			if err := probe.WriteHeader(&tar.Header{Name: string(data), Typeflag: tar.TypeReg, Mode: 0644, Size: 6, Format: tar.FormatPAX}); err != nil {
				return
			}
			data = imageTar(t, imageEntry{name: "link", kind: tar.TypeSymlink, link: parent}, imageEntry{name: string(data), body: "escape"})
		}
		var rec ecosystem.GuestImageRecord
		switch codec % 6 {
		case 0, 3, 4:
			name := map[uint8]string{0: "", 3: "gzip", 4: "zstd"}[codec%6]
			data, rec = imageRecord(t, data, name)
		default:
			media := map[uint8]string{1: "application/vnd.oci.image.layer.v1.tar+gzip", 2: "application/vnd.oci.image.layer.v1.tar+zstd", 5: "unsupported"}[codec%6]
			rec = ecosystem.GuestImageRecord{Type: "layer", Size: int64(len(data)), MediaType: media, Digest: fmt.Sprintf("sha256:%x", sha256.Sum256(data)), DiffID: fmt.Sprintf("sha256:%x", sha256.Sum256(nil))}
		}
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		layerErr := im.layer(ctx, bytes.NewReader(data), rec)
		// An over-limit read/header may be counted before it is rejected.
		if im.extractedBytes > im.maxBytes || im.bytes > im.maxBytes+1 || im.files > im.maxFiles+1 || (layerErr == nil && (im.files > im.maxFiles || im.bytes > im.maxBytes)) {
			t.Fatalf("caps: err=%v bytes=%d extracted=%d files=%d limits=%d/%d", layerErr, im.bytes, im.extractedBytes, im.files, im.maxBytes, im.maxFiles)
		}
		var files, diskBytes int64
		var uniqueFiles []os.FileInfo
		err = filepath.WalkDir(parent, func(name string, entry os.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if name == parent || name == sentinel {
				return nil
			}
			if name != dir && !strings.HasPrefix(name, dir+string(os.PathSeparator)) {
				t.Errorf("created outside root: %s", name)
				return nil
			}
			if name == dir {
				// Tar metadata may legitimately remove directory read access.
				return root.Chmod(".", 0700)
			}
			files++
			info, err := entry.Info()
			if err != nil {
				return err
			}
			// Production explicitly permits Linux devices, setuid/setgid and
			// security.capability. Darwin explicitly refuses device creation.
			if runtime.GOOS != "linux" && info.Mode()&(os.ModeDevice|os.ModeNamedPipe) != 0 {
				t.Errorf("unexpected special file: %s", name)
			}
			if info.IsDir() {
				rel, err := filepath.Rel(dir, name)
				if err != nil {
					return err
				}
				return root.Chmod(rel, info.Mode()|0700)
			}
			if info.Mode().IsRegular() {
				if os.SameFile(info, sentinelInfo) {
					t.Errorf("hardlink reaches outside root: %s", name)
				}
				seen := false
				for _, previous := range uniqueFiles {
					seen = seen || os.SameFile(info, previous)
				}
				if !seen {
					uniqueFiles = append(uniqueFiles, info)
					diskBytes += info.Size()
				}
				if info.Size() > im.maxFileBytes {
					t.Errorf("disk cap exceeded by %s: %d > %d", name, info.Size(), im.maxFileBytes)
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		if files > im.maxFiles || diskBytes > im.maxBytes {
			t.Fatalf("filesystem caps: files=%d bytes=%d", files, diskBytes)
		}
		for _, target := range []string{filepath.Join(parent, "escape"), filepath.Join(parent, "init")} {
			if _, err := os.Lstat(target); !os.IsNotExist(err) {
				t.Errorf("escape target exists: %s: %v", target, err)
			}
		}
		if raw, err := os.ReadFile(sentinel); err != nil || string(raw) != "unchanged" {
			t.Fatalf("outside sentinel modified: %q: %v", raw, err)
		}
	})
}

func fuzzTarChecksum(header []byte) {
	for i := 148; i < 156; i++ {
		header[i] = ' '
	}
	sum := 0
	for _, b := range header[:512] {
		sum += int(b)
	}
	copy(header[148:156], fmt.Sprintf("%06o\x00 ", sum))
}

func FuzzPlanGuestInit(f *testing.F) {
	for _, disks := range [][]ecosystem.BootDisk{
		{{Device: "vda", Path: "/"}},
		{{Device: "vda", Path: "/", Overlay: true}, {Device: "vdb", New: true, Upper: true}, {Device: "vdc", Path: "/data", New: true}},
		{{Device: "vda", Path: "/", Import: true}},
		{{Device: "vda", Path: "/"}, {Device: "vdb", Path: "/data", New: true}, {Device: "vdc", Path: "/cache"}},
		{{Device: "vda", Path: "/"}, {Device: "vdb", Path: "/work space:semicolon;colon:", New: true}},
	} {
		descriptor, err := ecosystem.EncodeBootDisks(disks)
		if err != nil {
			f.Fatal(err)
		}
		cmdline := "console=ttyS0 naoki.mode=boot naoki.disks=" + descriptor
		f.Add(cmdline)
		f.Add(cmdline + " naoki.mode=boot")
		f.Add(cmdline + " naoki.disks=" + descriptor)
	}
	for _, value := range []string{"", "naoki.mode=export", "naoki.mode=boot naoki.disks=%%%", "naoki.mode=boot naoki.disks=" + strings.Repeat("A", 2049)} {
		f.Add(value)
	}
	for _, name := range []string{"/a/../b", "/run/data", "relative", "/data\u0000"} {
		raw := `[{"device":"vda","path":"/"},{"device":"vdb","path":"` + name + `"}]`
		f.Add("naoki.mode=boot naoki.disks=" + base64.RawURLEncoding.EncodeToString([]byte(raw)))
	}
	devicePattern := regexp.MustCompile(`^/dev/vd[a-z]$`)
	f.Fuzz(func(t *testing.T, cmdline string) {
		defer guestFuzzBudget(t)()
		steps, err := planGuestInit(cmdline)
		if err != nil {
			return
		}
		var descriptor string
		for _, field := range strings.Fields(cmdline) {
			if strings.HasPrefix(field, "naoki.disks=") {
				descriptor = strings.TrimPrefix(field, "naoki.disks=")
			}
		}
		disks, err := ecosystem.ParseBootDisks(descriptor)
		if err != nil || len(steps) > 26*4+8 {
			t.Fatal("invalid accepted plan")
		}
		declared := map[string]string{}
		for _, disk := range disks {
			target := "/newroot" + disk.Path
			if disk.Path == "/" {
				target = "/newroot"
			}
			if disk.Overlay {
				target = "/lower"
			}
			if disk.Upper {
				target = "/upper"
			}
			declared["/dev/"+disk.Device] = target
		}
		for _, step := range steps {
			switch step.Kind {
			case "seed", "mount", "grow", "import", "lower":
				if !devicePattern.MatchString(step.Device) || declared[step.Device] == "" {
					t.Fatalf("invalid device: %+v", step)
				}
				if step.Kind != "seed" && step.Target != declared[step.Device] {
					t.Fatalf("undeclared mount: %+v", step)
				}
			case "empty", "trusted", "switch", "overlay":
				if step.Device != "" {
					t.Fatalf("unexpected device: %+v", step)
				}
			default:
				t.Fatalf("unknown step: %+v", step)
			}
			if disks[0].Overlay {
				if step.Device == "/dev/vda" && step.Kind != "lower" {
					t.Fatalf("overlay lower modified: %+v", step)
				}
				if step.Target == "/lower" || step.Target == "/upper" {
					continue
				}
			}
			if step.Target == "" && step.Kind == "seed" {
				continue
			}
			if path.Clean(step.Target) != step.Target || (step.Target != "/newroot" && !strings.HasPrefix(step.Target, "/newroot/")) || strings.ContainsRune(step.Target, 0) {
				t.Fatalf("target escapes newroot: %+v", step)
			}
		}
	})
}
