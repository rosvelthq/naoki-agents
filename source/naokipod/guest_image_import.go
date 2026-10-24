package main

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path"
	"strings"
	"time"

	"github.com/klauspost/compress/zstd"
	"naokiagents/services/ecosystem"
)

type imageMetadataOps interface {
	Special(*os.Root, string, *tar.Header) error
	Chmod(*os.Root, string, os.FileMode) error
	Xattrs(*os.Root, string, map[string]string) error
	SymlinkTime(*os.Root, string, *tar.Header) error
}

type imageImport struct {
	root               *os.Root
	ops                imageMetadataOps
	maxBytes, maxFiles int64
	// A file larger than the whole import disk can never fit; rejecting it
	// from its header avoids decompressing a bomb until ENOSPC.
	maxFileBytes   int64
	bytes, files   int64
	extractedBytes int64
}

type importReader struct {
	ctx       context.Context
	r         io.Reader
	remaining *int64
}

func (r importReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	if int64(len(p)) > *r.remaining+1 {
		p = p[:*r.remaining+1]
	}
	n, err := r.r.Read(p)
	*r.remaining -= int64(n)
	if *r.remaining < 0 {
		return n, fmt.Errorf("image byte cap exceeded")
	}
	return n, err
}

func imageName(name string) (string, error) {
	if strings.HasPrefix(name, "/") || strings.ContainsRune(name, 0) {
		return "", fmt.Errorf("absolute/invalid tar name")
	}
	for _, part := range strings.Split(name, "/") {
		if part == ".." {
			return "", fmt.Errorf("tar traversal")
		}
	}
	name = path.Clean(name)
	if name == "." {
		return name, nil
	}
	if name == "" {
		return "", fmt.Errorf("empty tar name")
	}
	return name, nil
}

func (im *imageImport) layer(ctx context.Context, source io.Reader, rec ecosystem.GuestImageRecord) error {
	if rec.Size < 0 || rec.Size > ecosystem.GuestImageMaxBytes || !imageHash(rec.Digest) || !imageHash(rec.DiffID) {
		return fmt.Errorf("invalid layer descriptor")
	}
	compressed := sha256.New()
	limited := &io.LimitedReader{R: source, N: rec.Size}
	raw := io.TeeReader(limited, compressed)
	var decoded io.Reader
	switch rec.MediaType {
	case "application/vnd.oci.image.layer.v1.tar+gzip", "application/vnd.docker.image.rootfs.diff.tar.gzip":
		r, err := gzip.NewReader(raw)
		if err != nil {
			return err
		}
		defer r.Close()
		decoded = r
	case "application/vnd.oci.image.layer.v1.tar+zstd":
		r, err := zstd.NewReader(raw, zstd.WithDecoderConcurrency(1), zstd.WithDecoderMaxMemory(64<<20))
		if err != nil {
			return err
		}
		defer r.Close()
		decoded = r
	case "application/vnd.oci.image.layer.v1.tar":
		decoded = raw
	default:
		return fmt.Errorf("unsupported layer media type %q", rec.MediaType)
	}
	remaining := im.maxBytes - im.bytes
	initial := remaining
	diff := sha256.New()
	stream := io.TeeReader(importReader{ctx, decoded, &remaining}, diff)
	err := im.extract(ctx, stream)
	if err == nil {
		_, err = io.Copy(io.Discard, stream)
	}
	im.bytes += initial - remaining
	if err != nil {
		return err
	}
	if limited.N != 0 {
		return fmt.Errorf("truncated or trailing compressed layer")
	}
	if fmt.Sprintf("sha256:%x", compressed.Sum(nil)) != rec.Digest {
		return fmt.Errorf("compressed digest mismatch")
	}
	if fmt.Sprintf("sha256:%x", diff.Sum(nil)) != rec.DiffID {
		return fmt.Errorf("DiffID mismatch")
	}
	return nil
}

func imageHash(s string) bool {
	if len(s) != 71 || !strings.HasPrefix(s, "sha256:") {
		return false
	}
	for _, c := range s[7:] {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}

func (im *imageImport) extract(ctx context.Context, r io.Reader) error {
	tr := tar.NewReader(r)
	current := map[string]bool{}
	dirs := map[string]*tar.Header{}
	pendingLinks := map[string]*tar.Header{}
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		if h.Uid < 0 || h.Gid < 0 || uint64(h.Uid) >= 1<<32 || uint64(h.Gid) >= 1<<32 {
			return fmt.Errorf("invalid numeric ownership")
		}
		im.files++
		if im.files > im.maxFiles {
			return fmt.Errorf("image file count cap exceeded")
		}
		metadataSize := len(h.Name) + len(h.Linkname) + len(h.Uname) + len(h.Gname)
		for k, v := range h.PAXRecords {
			metadataSize += len(k) + len(v)
		}
		if metadataSize > ecosystem.GuestImageHeaderBytes {
			return fmt.Errorf("tar metadata cap exceeded")
		}
		name, err := imageName(h.Name)
		if err != nil {
			return err
		}
		base, parent := path.Base(name), path.Dir(name)
		if err := im.parents(parent); err != nil {
			return err
		}
		if base == ".wh..wh..opq" {
			if err := im.removeLower(parent, current); err != nil {
				return err
			}
			continue
		}
		if strings.HasPrefix(base, ".wh.") {
			suffix := strings.TrimPrefix(base, ".wh.")
			if suffix == "." || suffix == ".." {
				return fmt.Errorf("invalid whiteout")
			}
			target := path.Join(parent, suffix)
			if base == ".wh." || target == parent {
				return fmt.Errorf("invalid whiteout")
			}
			if err := im.removeLowerEntry(target, current); err != nil {
				return err
			}
			continue
		}
		delete(pendingLinks, name)
		// Remove the directory entry before creating a replacement, never open an
		// existing symlink for writing. os.Root confines all parent resolution.
		info, statErr := im.root.Lstat(name)
		if statErr != nil && !os.IsNotExist(statErr) {
			return statErr
		}
		if name != "." && !(h.Typeflag == tar.TypeDir && statErr == nil && info.IsDir()) {
			for pending := range pendingLinks {
				if strings.HasPrefix(pending, name+"/") {
					delete(pendingLinks, pending)
				}
			}
			if err := im.root.RemoveAll(name); err != nil {
				return err
			}
		}
		switch h.Typeflag {
		case tar.TypeDir:
			if err := im.root.MkdirAll(name, 0755); err != nil {
				return err
			}
			copyHeader := *h
			dirs[name] = &copyHeader
		case tar.TypeReg:
			if h.Size < 0 || h.Size > im.maxBytes-im.extractedBytes {
				return fmt.Errorf("extracted byte cap exceeded")
			}
			if im.maxFileBytes > 0 && h.Size > im.maxFileBytes {
				return fmt.Errorf("file %q (%d bytes) is larger than the import disk (%d bytes)", name, h.Size, im.maxFileBytes)
			}
			im.extractedBytes += h.Size
			f, err := im.root.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
			if err != nil {
				return err
			}
			_, err = io.Copy(f, tr)
			closeErr := f.Close()
			if err != nil {
				return err
			}
			if closeErr != nil {
				return closeErr
			}
		case tar.TypeSymlink:
			if err := im.root.Symlink(h.Linkname, name); err != nil {
				return err
			}
		case tar.TypeLink:
			target, err := imageName(h.Linkname)
			if err != nil {
				return err
			}
			info, err := im.root.Lstat(target)
			if os.IsNotExist(err) {
				copyHeader := *h
				pendingLinks[name] = &copyHeader
				current[name] = true
				continue
			}
			if err != nil {
				return err
			}
			if info.IsDir() {
				return fmt.Errorf("hardlink target must not be a directory")
			}
			if err := im.root.Link(target, name); err != nil {
				return err
			}
		case tar.TypeChar, tar.TypeBlock, tar.TypeFifo:
			if err := im.ops.Special(im.root, name, h); err != nil {
				return err
			}
		default:
			return fmt.Errorf("unsupported tar type %d", h.Typeflag)
		}
		current[name] = true
		if h.Typeflag != tar.TypeDir {
			if err := im.metadata(name, h); err != nil {
				return err
			}
		}
		if err := im.resolveLinks(ctx, pendingLinks, false); err != nil {
			return err
		}
	}
	if err := im.resolveLinks(ctx, pendingLinks, true); err != nil {
		return err
	}
	// Children alter directory timestamps; restore directories last.
	for name, h := range dirs {
		if info, err := im.root.Lstat(name); err == nil && info.IsDir() {
			if err := im.metadata(name, h); err != nil {
				return err
			}
		}
	}
	return nil
}

func (im *imageImport) removeLower(dir string, current map[string]bool) error {
	f, err := im.root.Open(dir)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	entries, err := f.ReadDir(-1)
	f.Close()
	if err != nil {
		return err
	}
	for _, e := range entries {
		if err := im.removeLowerEntry(path.Join(dir, e.Name()), current); err != nil {
			return err
		}
	}
	return nil
}
func (im *imageImport) removeLowerEntry(name string, current map[string]bool) error {
	if current[name] {
		info, err := im.root.Lstat(name)
		if os.IsNotExist(err) {
			return nil
		}
		if err != nil {
			return err
		}
		if info.IsDir() {
			return im.removeLower(name, current)
		}
		return nil
	}
	for entry := range current {
		if strings.HasPrefix(entry, name+"/") {
			return im.removeLower(name, current)
		}
	}
	return im.root.RemoveAll(name)
}

func (im *imageImport) metadata(name string, h *tar.Header) error {
	if err := im.root.Lchown(name, h.Uid, h.Gid); err != nil {
		return err
	}
	info, err := im.root.Lstat(name)
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return im.ops.SymlinkTime(im.root, name, h)
	}
	mode := os.FileMode(h.Mode & 0777)
	if h.Mode&04000 != 0 {
		mode |= os.ModeSetuid
	}
	if h.Mode&02000 != 0 {
		mode |= os.ModeSetgid
	}
	if h.Mode&01000 != 0 {
		mode |= os.ModeSticky
	}
	if err := im.ops.Chmod(im.root, name, mode); err != nil {
		return err
	}
	if (h.Typeflag == tar.TypeReg || h.Typeflag == tar.TypeDir || h.Typeflag == tar.TypeLink) && (info.Mode().IsRegular() || info.IsDir()) {
		if err := im.ops.Xattrs(im.root, name, imageHeaderXattrs(h)); err != nil {
			return err
		}
	}
	return im.root.Chtimes(name, h.ModTime, h.ModTime)
}

func imageHeaderXattrs(h *tar.Header) map[string]string {
	attrs := map[string]string{}
	for k, v := range h.PAXRecords {
		if name, ok := strings.CutPrefix(k, "SCHILY.xattr."); ok {
			attrs[name] = v
		}
	}
	return attrs
}
func imagePAXXattrs(attrs map[string]string) map[string]string {
	pax := map[string]string{}
	for k, v := range attrs {
		pax["SCHILY.xattr."+k] = v
	}
	return pax
}

// Count implicit directories too: a single deep tar name must not bypass the
// file limit by creating thousands of filesystem entries with one header.
func (im *imageImport) parents(parent string) error {
	current := "."
	for _, part := range strings.Split(parent, "/") {
		current = path.Join(current, part)
		info, err := im.root.Stat(current)
		if os.IsNotExist(err) {
			im.files++
			if im.files > im.maxFiles {
				return fmt.Errorf("image file count cap exceeded")
			}
			if err := im.root.Mkdir(current, 0755); err != nil {
				return err
			}
		} else if err != nil {
			return err
		} else if !info.IsDir() {
			return fmt.Errorf("tar parent is not a directory")
		}
	}
	return nil
}

func (im *imageImport) resolveLinks(ctx context.Context, pendingLinks map[string]*tar.Header, strict bool) error {
	for len(pendingLinks) > 0 {
		progressed := false
		for name, h := range pendingLinks {
			if err := ctx.Err(); err != nil {
				return err
			}
			target, err := imageName(h.Linkname)
			if err != nil {
				return err
			}
			info, err := im.root.Lstat(target)
			if os.IsNotExist(err) {
				continue
			}
			if err != nil {
				return err
			}
			if info.IsDir() {
				return fmt.Errorf("hardlink target must not be a directory")
			}
			if err := im.root.Link(target, name); err != nil {
				return err
			}
			if err := im.metadata(name, h); err != nil {
				return err
			}
			delete(pendingLinks, name)
			progressed = true
		}
		if !progressed {
			if !strict {
				return nil
			}
			return fmt.Errorf("unresolved hardlinks in layer")
		}
	}
	return nil
}

func receiveGuestLayers(ctx context.Context, conn io.Reader, im *imageImport) error {
	var compressed int64
	for layers := 0; ; layers++ {
		rec, err := ecosystem.ReadGuestImageRecord(conn)
		if err != nil {
			return err
		}
		if rec.Type == "end" {
			break
		}
		compressed += rec.Size
		if rec.Type != "layer" || layers >= 4096 || rec.Size < 0 || compressed > ecosystem.GuestImageMaxBytes {
			return fmt.Errorf("import input limit")
		}
		if err := im.layer(ctx, conn, rec); err != nil {
			return err
		}
	}

	return nil
}

// The final frame is best effort and bounded even if the host stopped reading.
func runGuestImport(conn interface {
	io.Writer
	SetWriteDeadline(time.Time) error
}, run func() error) error {
	err := run()
	if err != nil {
		_ = conn.SetWriteDeadline(time.Now().Add(time.Second))
		_ = ecosystem.WriteGuestImageRecord(conn, ecosystem.GuestImageRecord{Type: "error", Reason: ecosystem.GuestImageErrorReason(err.Error())})
	}
	return err
}
