//go:build linux || darwin

package main

import (
	"archive/tar"
	"context"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
	"syscall"

	"golang.org/x/sys/unix"
)

// deviceOf is injectable so mount boundaries can be tested without mounts.
type imageExport struct {
	deviceOf func(os.FileInfo) uint64
	xattrs   func(*os.Root, string) (map[string]string, error)
	excluded map[string]bool
}

func newImageExport() imageExport {
	return imageExport{
		deviceOf: func(info os.FileInfo) uint64 { return uint64(info.Sys().(*syscall.Stat_t).Dev) },
		xattrs:   readImageXattrs,
		excluded: map[string]bool{"proc": true, "sys": true, "dev": true, "run": true, "tmp": true, "var/tmp": true, "lost+found": true, ".naoki": true, "usr/local/lib/naoki/runtime.env": true},
	}
}
func (ex imageExport) stream(ctx context.Context, root *os.Root, out io.Writer) error {
	info, err := root.Stat(".")
	if err != nil {
		return err
	}
	device := ex.deviceOf(info)
	tw := tar.NewWriter(out)
	links := map[uint64]string{}
	// Exclude the legacy runtime env even when a parent or the file is a link.
	legacy := filepath.Join(root.Name(), "usr/local/lib/naoki/runtime.env")
	if resolved, err := filepath.EvalSymlinks(legacy); err == nil {
		if rel, err := filepath.Rel(root.Name(), resolved); err == nil && rel != ".." && !strings.HasPrefix(rel, "../") {
			ex.excluded[filepath.ToSlash(rel)] = true
		}
	}
	var walk func(string) error
	walk = func(name string) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if ex.excluded[name] {
			return nil
		}
		info, err := root.Lstat(name)
		if err != nil {
			return err
		}
		if ex.deviceOf(info) != device {
			return nil
		}
		st, ok := info.Sys().(*syscall.Stat_t)
		if !ok {
			return fmt.Errorf("missing inode metadata")
		}
		link := ""
		if info.Mode()&os.ModeSymlink != 0 {
			link, err = root.Readlink(name)
			if err != nil {
				return err
			}
		}
		// Sockets have no portable tar representation and carry no image data.
		if info.Mode()&os.ModeSocket != 0 {
			return nil
		}
		h, err := tar.FileInfoHeader(info, link)
		if err != nil {
			return err
		}
		h.Name = name
		h.Uname = ""
		h.Gname = ""
		h.Uid = int(st.Uid)
		h.Gid = int(st.Gid)
		h.Format = tar.FormatPAX
		if h.Typeflag == tar.TypeChar || h.Typeflag == tar.TypeBlock {
			h.Devmajor = int64(unix.Major(uint64(st.Rdev)))
			h.Devminor = int64(unix.Minor(uint64(st.Rdev)))
		}
		if !info.IsDir() && st.Nlink > 1 {
			if first, ok := links[st.Ino]; ok {
				h.Typeflag = tar.TypeLink
				h.Linkname = first
				h.Size = 0
			} else {
				links[st.Ino] = name
			}
		}
		if info.Mode().IsRegular() || info.IsDir() {
			var attrs map[string]string
			attrs, err = ex.xattrs(root, name)
			h.PAXRecords = imagePAXXattrs(attrs)
			if err != nil {
				return err
			}
		}
		if err := tw.WriteHeader(h); err != nil {
			return err
		}
		if h.Typeflag == tar.TypeReg {
			f, err := root.Open(name)
			if err != nil {
				return err
			}
			_, err = io.CopyN(tw, f, h.Size)
			f.Close()
			if err != nil {
				return err
			}
		}
		if info.IsDir() {
			f, err := root.Open(name)
			if err != nil {
				return err
			}
			entries, err := f.ReadDir(-1)
			f.Close()
			if err != nil {
				return err
			}
			for _, entry := range entries {
				if err := walk(path.Join(name, entry.Name())); err != nil {
					return err
				}
			}
		}
		return nil
	}
	if err := walk("."); err != nil {
		return err
	}
	return tw.Close()
}
