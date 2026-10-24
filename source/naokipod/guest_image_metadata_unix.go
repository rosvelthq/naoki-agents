//go:build linux || darwin

package main

import (
	"archive/tar"
	"fmt"
	"golang.org/x/sys/unix"
	"os"
	"path"
	"strings"
)

type nativeImageMetadata struct{}

func (nativeImageMetadata) Chmod(root *os.Root, name string, mode os.FileMode) error {
	return root.Chmod(name, mode)
}

func allowedImageXattr(name string) bool {
	return name == "security.capability" || strings.HasPrefix(name, "user.")
}
func (nativeImageMetadata) Xattrs(root *os.Root, name string, attrs map[string]string) error {
	if len(attrs) == 0 {
		return nil
	}
	info, err := root.Lstat(name)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() && !info.IsDir() {
		return nil
	}
	f, err := root.OpenFile(name, os.O_RDONLY|unix.O_NOFOLLOW|unix.O_NOCTTY|unix.O_NONBLOCK, 0)
	if err != nil {
		return err
	}
	defer f.Close()
	for k, v := range attrs {
		if allowedImageXattr(k) {
			if err := unix.Fsetxattr(int(f.Fd()), k, []byte(v), 0); err != nil {
				return err
			}
		}
	}
	return nil
}
func (nativeImageMetadata) SymlinkTime(root *os.Root, name string, h *tar.Header) error {
	dir, err := root.Open(path.Dir(name))
	if err != nil {
		return err
	}
	defer dir.Close()
	ts := unix.NsecToTimespec(h.ModTime.UnixNano())
	return unix.UtimesNanoAt(int(dir.Fd()), path.Base(name), []unix.Timespec{ts, ts}, unix.AT_SYMLINK_NOFOLLOW)
}
func readImageXattrs(root *os.Root, name string) (map[string]string, error) {
	f, err := root.OpenFile(name, os.O_RDONLY|unix.O_NOFOLLOW|unix.O_NOCTTY|unix.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	n, err := unix.Flistxattr(int(f.Fd()), nil)
	if err == unix.ENOTSUP {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if n > 1<<20 {
		return nil, fmt.Errorf("xattr metadata limit")
	}
	buf := make([]byte, n)
	n, err = unix.Flistxattr(int(f.Fd()), buf)
	if err != nil {
		return nil, err
	}
	attrs := map[string]string{}
	total := n
	for _, key := range strings.Split(string(buf[:n]), "\x00") {
		if !allowedImageXattr(key) {
			continue
		}
		size, err := unix.Fgetxattr(int(f.Fd()), key, nil)
		if err != nil {
			return nil, err
		}
		total += size
		if total > 1<<20 {
			return nil, fmt.Errorf("xattr metadata limit")
		}
		value := make([]byte, size)
		size, err = unix.Fgetxattr(int(f.Fd()), key, value)
		if err != nil {
			return nil, err
		}
		attrs[key] = string(value[:size])
	}
	return attrs, nil
}
