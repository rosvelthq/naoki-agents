package main

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// guestPath interprets absolute links relative to the guest root (as the guest
// kernel does). Every subsequent operation still uses os.Root, so a link swap
// between resolution and use cannot redirect an operation onto the host.
func guestPath(root *os.Root, name string) (string, error) {
	pending := strings.Split(filepath.ToSlash(name), "/")
	var resolved []string
	links := 0
	for len(pending) > 0 {
		part := pending[0]
		pending = pending[1:]
		switch part {
		case "", ".":
			continue
		case "..":
			if len(resolved) > 0 {
				resolved = resolved[:len(resolved)-1]
			}
			continue
		}
		candidate := strings.Join(append(append([]string{}, resolved...), part), "/")
		info, err := root.Lstat(candidate)
		if os.IsNotExist(err) {
			return strings.TrimPrefix(filepath.Clean("/"+candidate+"/"+strings.Join(pending, "/")), "/"), nil
		}
		if err != nil {
			return "", err
		}
		if info.Mode()&os.ModeSymlink == 0 {
			resolved = append(resolved, part)
			continue
		}
		links++
		if links > 40 {
			return "", fmt.Errorf("too many guest symlinks in %s", name)
		}
		target, err := root.Readlink(candidate)
		if err != nil {
			return "", err
		}
		if filepath.IsAbs(target) {
			resolved = nil
		}
		pending = append(strings.Split(filepath.ToSlash(target), "/"), pending...)
	}
	if len(resolved) == 0 {
		return ".", nil
	}
	return strings.Join(resolved, "/"), nil
}

func guestParentPath(root *os.Root, name string) (string, error) {
	parent, err := guestPath(root, filepath.Dir(name))
	if err != nil {
		return "", err
	}
	return filepath.Join(parent, filepath.Base(name)), nil
}

// replaceRootFile never opens an image-supplied inode for writing. Root confines
// parent resolution; unlink plus exclusive creation also avoids hardlinks,
// symlinks, and special files at the final component.
func replaceRootFile(root *os.Root, name string, data []byte, mode fs.FileMode) error {
	name, err := guestParentPath(root, name)
	if err != nil {
		return err
	}
	if err := root.MkdirAll(filepath.Dir(name), 0o755); err != nil {
		return err
	}
	if err := root.Remove(name); err != nil && !os.IsNotExist(err) {
		return err
	}
	f, err := root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	closeErr := f.Close()
	if err != nil {
		return err
	}
	return closeErr
}

// applyRootfsContract copies the trusted, freshly generated runtime overlay.
// Shell utilities must only operate on the overlay, never on the guest tree.
func applyRootfsContract(target, overlay string) error {
	root, err := os.OpenRoot(target)
	if err != nil {
		return err
	}
	defer root.Close()
	err = filepath.WalkDir(overlay, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		name, err := filepath.Rel(overlay, path)
		if err != nil || name == "." {
			return err
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		switch {
		case entry.IsDir():
			dest, err := guestPath(root, name)
			if err != nil {
				return err
			}
			if err := root.MkdirAll(dest, info.Mode().Perm()); err != nil {
				return err
			}
			if name == "tmp" || name == "var/tmp" {
				return root.Chmod(dest, 0o777|os.ModeSticky)
			}
			return nil
		case info.Mode().IsRegular():
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			return replaceRootFile(root, name, data, info.Mode().Perm())
		case info.Mode()&os.ModeSymlink != 0 && name == "sbin/init":
			dest, err := guestParentPath(root, name)
			if err != nil {
				return err
			}
			if err := root.Remove(dest); err != nil && !os.IsNotExist(err) {
				return err
			}
			return root.Symlink("/usr/local/lib/naoki/init", dest)
		default:
			return fmt.Errorf("unexpected runtime overlay entry %s", name)
		}
	})
	if err != nil {
		return err
	}
	for _, name := range []string{
		"etc/init.d/naoki-guest",
		"etc/systemd/system/naoki-pod-agent.service",
		"etc/systemd/system/naoki-pod-prep.service",
		"etc/systemd/system/nkpod.service",
		"etc/systemd/system/multi-user.target.wants/naoki-pod-agent.service",
		"etc/systemd/system/multi-user.target.wants/naoki-pod-prep.service",
		"etc/systemd/system/multi-user.target.wants/nkpod.service",
		"etc/systemd/system/docker.service.d/naoki.conf",
		"usr/local/lib/naoki/runtime.env",
	} {
		dest, err := guestParentPath(root, name)
		if err != nil {
			return err
		}
		if err := root.Remove(dest); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	if _, err := os.Stat(filepath.Join(overlay, "usr/local/lib/naoki/oci-start.sh")); os.IsNotExist(err) {
		dest, err := guestParentPath(root, "usr/local/lib/naoki/oci-start.sh")
		if err != nil {
			return err
		}
		if err := root.Remove(dest); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	executable := func(name string) bool {
		dest, err := guestPath(root, name)
		if err != nil {
			return false
		}
		info, err := root.Stat(dest)
		return err == nil && info.Mode().IsRegular() && info.Mode().Perm()&0o111 != 0
	}
	if !executable("bin/sh") && !executable("usr/bin/sh") {
		return fmt.Errorf("pod-runtime contract: no confined /bin/sh")
	}
	if !executable("usr/local/bin/nkpod") {
		return fmt.Errorf("pod-runtime contract: nkpod missing")
	}
	return nil
}

func validEnvName(name string) bool {
	if name == "" {
		return false
	}
	for i, c := range name {
		if c != '_' && !(c >= 'A' && c <= 'Z') && !(c >= 'a' && c <= 'z') && !(i > 0 && c >= '0' && c <= '9') {
			return false
		}
	}
	return true
}

func runtimeEnvContents(keys []string, env map[string]string) ([]byte, error) {
	var b strings.Builder
	for _, k := range keys {
		if !validEnvName(k) || strings.ContainsRune(env[k], 0) {
			return nil, fmt.Errorf("invalid runtime environment variable %q", k)
		}
		fmt.Fprintf(&b, "%s=%s\n", k, shellQuote(env[k]))
	}
	return []byte(b.String()), nil
}
