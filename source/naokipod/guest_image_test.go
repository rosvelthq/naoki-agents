//go:build linux || darwin

package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/klauspost/compress/zstd"
	"naokiagents/services/ecosystem"
)

type imageEntry struct {
	name, body, link string
	kind             byte
	mode             int64
	attrs            map[string]string
}

func imageTar(t *testing.T, entries ...imageEntry) []byte {
	t.Helper()
	var out bytes.Buffer
	tw := tar.NewWriter(&out)
	for _, e := range entries {
		if e.kind == 0 {
			e.kind = tar.TypeReg
		}
		if e.mode == 0 {
			e.mode = 0644
		}
		h := &tar.Header{Name: e.name, Typeflag: e.kind, Mode: e.mode, Uid: os.Getuid(), Gid: os.Getgid(), Linkname: e.link, ModTime: time.Unix(1700000000, 123456789), PAXRecords: imagePAXXattrs(e.attrs), Format: tar.FormatPAX}
		if e.kind == tar.TypeReg {
			h.Size = int64(len(e.body))
		}
		if err := tw.WriteHeader(h); err != nil {
			t.Fatal(err)
		}
		if h.Size > 0 {
			if _, err := io.WriteString(tw, e.body); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}
func imageRecord(t *testing.T, raw []byte, codec string) ([]byte, ecosystem.GuestImageRecord) {
	t.Helper()
	data := raw
	media := "application/vnd.oci.image.layer.v1.tar"
	var out bytes.Buffer
	switch codec {
	case "gzip":
		w := gzip.NewWriter(&out)
		w.Write(raw)
		w.Close()
		data = out.Bytes()
		media += "+gzip"
	case "zstd":
		w, err := zstd.NewWriter(&out)
		if err != nil {
			t.Fatal(err)
		}
		w.Write(raw)
		w.Close()
		data = out.Bytes()
		media += "+zstd"
	}
	return data, ecosystem.GuestImageRecord{Type: "layer", MediaType: media, Size: int64(len(data)), Digest: fmt.Sprintf("sha256:%x", sha256.Sum256(data)), DiffID: fmt.Sprintf("sha256:%x", sha256.Sum256(raw))}
}
func testImageImporter(t *testing.T) (*imageImport, string) {
	t.Helper()
	dir := t.TempDir()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { root.Close() })
	return &imageImport{root: root, ops: nativeImageMetadata{}, maxBytes: 64 << 20, maxFiles: 1000}, dir
}
func applyTestLayer(t *testing.T, im *imageImport, codec string, entries ...imageEntry) {
	t.Helper()
	data, rec := imageRecord(t, imageTar(t, entries...), codec)
	if err := im.layer(context.Background(), bytes.NewReader(data), rec); err != nil {
		t.Fatal(err)
	}
}
func TestGuestImageWhiteoutsAndHardlinks(t *testing.T) {
	im, dir := testImageImporter(t)
	applyTestLayer(t, im, "gzip", imageEntry{name: "gone", body: "old"}, imageEntry{name: "d/old", body: "lower"}, imageEntry{name: "source", body: "linked"})
	applyTestLayer(t, im, "zstd", imageEntry{name: "alias", kind: tar.TypeLink, link: "source"}, imageEntry{name: ".wh.gone"}, imageEntry{name: "d/new", body: "upper"}, imageEntry{name: "d/.wh..wh..opq"})
	for _, name := range []string{"gone", "d/old", ".wh.gone", "d/.wh..wh..opq"} {
		if _, err := os.Lstat(filepath.Join(dir, name)); !os.IsNotExist(err) {
			t.Fatal(name, err)
		}
	}
	a, _ := os.Stat(filepath.Join(dir, "source"))
	b, _ := os.Stat(filepath.Join(dir, "alias"))
	if !os.SameFile(a, b) {
		t.Fatal("hardlinks not preserved")
	}
	if raw, err := os.ReadFile(filepath.Join(dir, "d/new")); err != nil || string(raw) != "upper" {
		t.Fatal(string(raw), err)
	}
}
func TestGuestImageConfinedExtraction(t *testing.T) {
	for _, tc := range []struct {
		name    string
		entries []imageEntry
	}{
		{"absolute-parent", []imageEntry{{name: "etc", kind: tar.TypeSymlink, link: "/"}, {name: "etc/init", body: "compromise"}}},
		{"relative-parent", []imageEntry{{name: "a", kind: tar.TypeSymlink, link: "../../x"}, {name: "a/init", body: "compromise"}}},
		{"absolute-name", []imageEntry{{name: "/escape", body: "bad"}}},
		{"parent-name", []imageEntry{{name: "a/../escape", body: "bad"}}},
		{"hardlink", []imageEntry{{name: "a", kind: tar.TypeLink, link: "../escape"}}},
		{"whiteout-parent", []imageEntry{{name: ".wh..."}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			im, _ := testImageImporter(t)
			data, rec := imageRecord(t, imageTar(t, tc.entries...), "gzip")
			if err := im.layer(context.Background(), bytes.NewReader(data), rec); err == nil {
				t.Fatal("escape accepted")
			}
		})
	}
	im, _ := testImageImporter(t)
	applyTestLayer(t, im, "", imageEntry{name: "absolute", kind: tar.TypeSymlink, link: "/etc/passwd"})
	if target, err := im.root.Readlink("absolute"); err != nil || target != "/etc/passwd" {
		t.Fatal(target, err)
	}
}
func TestGuestImageLimitsAndIntegrity(t *testing.T) {
	for _, tc := range []string{"bomb", "files", "diff", "compressed", "truncated", "deadline", "metadata"} {
		t.Run(tc, func(t *testing.T) {
			im, _ := testImageImporter(t)
			raw := imageTar(t, imageEntry{name: "one", body: strings.Repeat("a", 1<<20)}, imageEntry{name: "two"})
			data, rec := imageRecord(t, raw, "gzip")
			ctx := context.Background()
			switch tc {
			case "bomb":
				im.maxBytes = 4096
			case "files":
				im.maxFiles = 1
			case "diff":
				rec.DiffID = "sha256:" + strings.Repeat("0", 64)
			case "compressed":
				rec.Digest = "sha256:" + strings.Repeat("0", 64)
			case "truncated":
				data = data[:len(data)-5]
			case "deadline":
				var cancel context.CancelFunc
				ctx, cancel = context.WithCancel(ctx)
				cancel()
			case "metadata":
				header := append([]byte(nil), raw[:512]...)
				copy(header[124:136], []byte(fmt.Sprintf("%011o\x00", (1<<20)+1)))
				for i := 148; i < 156; i++ {
					header[i] = 32
				}
				sum := 0
				for _, b := range header {
					sum += int(b)
				}
				copy(header[148:156], []byte(fmt.Sprintf("%06o\x00 ", sum)))
				data, rec = imageRecord(t, header, "gzip")
			}
			if err := im.layer(ctx, bytes.NewReader(data), rec); err == nil {
				t.Fatal("invalid layer accepted")
			}
		})
	}
}

func TestGuestImageRejectsFileLargerThanDiskFromHeader(t *testing.T) {
	im, _ := testImageImporter(t)
	im.maxFileBytes = 4096
	raw := imageTar(t, imageEntry{name: "big", body: strings.Repeat("a", 1<<20)})
	data, rec := imageRecord(t, raw, "gzip")
	err := im.layer(context.Background(), bytes.NewReader(data), rec)
	if err == nil || !strings.Contains(err.Error(), "larger than the import disk") {
		t.Fatalf("err = %v", err)
	}
	if im.bytes > 64<<10 {
		t.Fatalf("decompressed %d bytes before rejecting", im.bytes)
	}
}

type recordingImageMetadata struct {
	nativeImageMetadata
	special []*tar.Header
	attrs   map[string]string
	modes   map[string]os.FileMode
}

func (m *recordingImageMetadata) Chmod(root *os.Root, name string, mode os.FileMode) error {
	if m.modes == nil {
		m.modes = map[string]os.FileMode{}
	}
	m.modes[name] = mode
	return root.Chmod(name, mode.Perm())
}

func (m *recordingImageMetadata) Special(root *os.Root, name string, h *tar.Header) error {
	copy := *h
	m.special = append(m.special, &copy)
	return root.WriteFile(name, nil, 0600)
}
func (m *recordingImageMetadata) Xattrs(_ *os.Root, _ string, attrs map[string]string) error {
	for k, v := range attrs {
		m.attrs[k] = v
	}
	return nil
}
func TestGuestImageSpecialMetadata(t *testing.T) {
	im, _ := testImageImporter(t)
	ops := &recordingImageMetadata{attrs: map[string]string{}}
	im.ops = ops
	applyTestLayer(t, im, "", imageEntry{name: "device", kind: tar.TypeChar}, imageEntry{name: "block", kind: tar.TypeBlock}, imageEntry{name: "pipe", kind: tar.TypeFifo}, imageEntry{name: "setuid", mode: 06755, attrs: map[string]string{"security.capability": "caps", "user.test": "hello"}})
	if len(ops.special) != 3 || ops.attrs["security.capability"] != "caps" || ops.attrs["user.test"] != "hello" {
		t.Fatal(ops)
	}
	if ops.modes["setuid"]&(os.ModeSetuid|os.ModeSetgid) != (os.ModeSetuid | os.ModeSetgid) {
		t.Fatal(ops.modes)
	}

}
func TestGuestImageExportRoundTrip(t *testing.T) {
	im, dir := testImageImporter(t)
	applyTestLayer(t, im, "", imageEntry{name: "d", kind: tar.TypeDir, mode: 0751}, imageEntry{name: "d/file", body: "contents", mode: 0751, attrs: map[string]string{"user.example": "value"}}, imageEntry{name: "link", kind: tar.TypeLink, link: "d/file", mode: 0751, attrs: map[string]string{"user.example": "value"}}, imageEntry{name: "sym", kind: tar.TypeSymlink, link: "/d/file"})
	var stream bytes.Buffer
	if err := newImageExport().stream(context.Background(), im.root, &stream); err != nil {
		t.Fatal(err)
	}
	target, other := testImageImporter(t)
	data, rec := imageRecord(t, stream.Bytes(), "zstd")
	if err := target.layer(context.Background(), bytes.NewReader(data), rec); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{".", "d", "d/file", "link", "sym"} {
		a, err := os.Lstat(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		b, err := os.Lstat(filepath.Join(other, name))
		if err != nil {
			t.Fatal(err)
		}
		sa, sb := a.Sys().(*syscall.Stat_t), b.Sys().(*syscall.Stat_t)
		if a.Mode() != b.Mode() || sa.Uid != sb.Uid || sa.Gid != sb.Gid || !a.ModTime().Equal(b.ModTime()) {
			t.Errorf("metadata differs for %s: %v / %v", name, a, b)
		}
		if a.Mode().IsRegular() {
			av, _ := os.ReadFile(filepath.Join(dir, name))
			bv, _ := os.ReadFile(filepath.Join(other, name))
			if !bytes.Equal(av, bv) {
				t.Fatal(name)
			}
			aa, err := readImageXattrs(im.root, name)
			if err != nil {
				t.Fatal(err)
			}
			ba, err := readImageXattrs(target.root, name)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(aa, ba) {
				t.Fatal(aa, ba)
			}
		}
	}
	a, _ := target.root.Stat("d/file")
	b, _ := target.root.Stat("link")
	if !os.SameFile(a, b) {
		t.Fatal("lost hardlink")
	}
	if link, _ := target.root.Readlink("sym"); link != "/d/file" {
		t.Fatal(link)
	}
}
func TestGuestImageExportExclusionsAndMounts(t *testing.T) {
	im, _ := testImageImporter(t)
	ex := newImageExport()
	for name := range ex.excluded {
		if err := im.root.MkdirAll(filepath.Dir(name), 0755); err != nil {
			t.Fatal(err)
		}
		if err := im.root.WriteFile(name, []byte("secret"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	im.root.MkdirAll("work", 0755)
	im.root.WriteFile("work/file", []byte("work disk"), 0600)
	im.root.WriteFile("keep", []byte("root"), 0600)
	original := ex.deviceOf
	ex.deviceOf = func(info os.FileInfo) uint64 {
		if info.Name() == "work" {
			return original(info) + 1
		}
		return original(info)
	}
	var stream bytes.Buffer
	if err := ex.stream(context.Background(), im.root, &stream); err != nil {
		t.Fatal(err)
	}
	tr := tar.NewReader(&stream)
	seen := map[string]bool{}
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		seen[h.Name] = true
		if ex.excluded[h.Name] || strings.HasPrefix(h.Name, "work") {
			t.Fatal("exported exclusion", h.Name)
		}
	}
	if !seen["keep"] {
		t.Fatal("missing root file")
	}
}
func TestGuestImageImportBootPlan(t *testing.T) {
	descriptor, err := ecosystem.EncodeBootDisks([]ecosystem.BootDisk{{Device: "vda", Path: "/", Import: true}})
	if err != nil {
		t.Fatal(err)
	}
	steps, err := planGuestInit("naoki.mode=boot naoki.disks=" + descriptor)
	if err != nil {
		t.Fatal(err)
	}
	var kinds []string
	for _, s := range steps {
		kinds = append(kinds, s.Kind)
	}
	if !reflect.DeepEqual(kinds, []string{"seed", "mount", "grow", "empty", "import", "grow", "trusted", "switch"}) {
		t.Fatal(kinds)
	}
}

func TestGuestImageNativeSetID(t *testing.T) {
	im, _ := testImageImporter(t)
	data, rec := imageRecord(t, imageTar(t, imageEntry{name: "setuid", mode: 06755}), "")
	if err := im.layer(context.Background(), bytes.NewReader(data), rec); err != nil {
		if os.IsPermission(err) {
			t.Skipf("sandbox denies setid chmod: %v", err)
		}
		t.Fatal(err)
	}
	info, err := im.root.Stat("setuid")
	if err != nil || info.Mode()&(os.ModeSetuid|os.ModeSetgid) != (os.ModeSetuid|os.ModeSetgid) {
		t.Fatal(info, err)
	}
}

func TestGuestImageEscapeLeavesOutsideUntouched(t *testing.T) {
	im, _ := testImageImporter(t)
	outside := t.TempDir()
	sentinel := filepath.Join(outside, "init")
	if err := os.WriteFile(sentinel, []byte("trusted"), 0600); err != nil {
		t.Fatal(err)
	}
	data, rec := imageRecord(t, imageTar(t, imageEntry{name: "etc", kind: tar.TypeSymlink, link: outside}, imageEntry{name: "etc/init", body: "replaced"}), "gzip")
	if err := im.layer(context.Background(), bytes.NewReader(data), rec); err == nil {
		t.Fatal("escape accepted")
	}
	got, err := os.ReadFile(sentinel)
	if err != nil || string(got) != "trusted" {
		t.Fatal("outside file modified", string(got), err)
	}
}

func TestGuestImageOpaqueRetainsOnlyCurrentDescendants(t *testing.T) {
	im, _ := testImageImporter(t)
	applyTestLayer(t, im, "", imageEntry{name: "d/nested/old", body: "lower"})
	applyTestLayer(t, im, "", imageEntry{name: "d/nested", kind: tar.TypeDir, mode: 0755}, imageEntry{name: "d/nested/new", body: "upper"}, imageEntry{name: "d/.wh..wh..opq"})
	if _, err := im.root.Lstat("d/nested/old"); !os.IsNotExist(err) {
		t.Fatal("lower descendant survived", err)
	}
	if raw, err := im.root.ReadFile("d/nested/new"); err != nil || string(raw) != "upper" {
		t.Fatal(string(raw), err)
	}
}

func TestGuestImageForwardHardlinksAndImplicitDirectoryCap(t *testing.T) {
	im, _ := testImageImporter(t)
	applyTestLayer(t, im, "", imageEntry{name: "first", kind: tar.TypeLink, link: "second"}, imageEntry{name: "second", kind: tar.TypeLink, link: "source"}, imageEntry{name: "source", body: "data"})
	a, _ := im.root.Stat("first")
	b, _ := im.root.Stat("source")
	if !os.SameFile(a, b) {
		t.Fatal("forward link not preserved")
	}
	capped, _ := testImageImporter(t)
	capped.maxFiles = 2
	data, rec := imageRecord(t, imageTar(t, imageEntry{name: "a/b/c/file", body: "data"}), "gzip")
	if err := capped.layer(context.Background(), bytes.NewReader(data), rec); err == nil {
		t.Fatal("implicit directories bypassed cap")
	}
}

func TestGuestImageHardlinkToSymlinkIsNeverResolved(t *testing.T) {
	im, _ := testImageImporter(t)
	applyTestLayer(t, im, "", imageEntry{name: "sym", kind: tar.TypeSymlink, link: "/outside"}, imageEntry{name: "alias", kind: tar.TypeLink, link: "sym"})
	a, _ := im.root.Lstat("sym")
	b, _ := im.root.Lstat("alias")
	if !os.SameFile(a, b) {
		t.Fatal("symlink inode not preserved")
	}
	if link, err := im.root.Readlink("alias"); err != nil || link != "/outside" {
		t.Fatal(link, err)
	}
	var buf bytes.Buffer
	if err := newImageExport().stream(context.Background(), im.root, &buf); err != nil {
		t.Fatal(err)
	}
	copy, _ := testImageImporter(t)
	data, rec := imageRecord(t, buf.Bytes(), "gzip")
	if err := copy.layer(context.Background(), bytes.NewReader(data), rec); err != nil {
		t.Fatal(err)
	}
	a, _ = copy.root.Lstat("sym")
	b, _ = copy.root.Lstat("alias")
	if !os.SameFile(a, b) {
		t.Fatal("symlink hardlink lost during roundtrip")
	}
}
