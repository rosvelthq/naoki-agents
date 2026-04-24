package kata

import (
	"context"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/containerd/containerd/v2/pkg/namespaces"
	"github.com/containerd/containerd/v2/pkg/oci"
	"naokiagents/service/core/ports/output"
)

// resolveMountedPath finds the longest matching bind mount in spec for containerPath
// and returns the host mount source root and a relative path under it ('.' for the mount root).
func resolveMountedPath(spec *oci.Spec, containerPath string) (hostRoot string, rel string, ok bool, err error) {
	if spec == nil {
		return "", "", false, fmt.Errorf("nil spec")
	}
	clean := path.Clean(containerPath)
	if !path.IsAbs(clean) {
		return "", "", false, fmt.Errorf("container path must be absolute")
	}

	var (
		bestMount string
		bestSrc   string
	)
	for _, m := range spec.Mounts {
		if m.Type != "bind" {
			continue
		}
		dest := path.Clean(m.Destination)
		if dest == "/" {
			continue
		}
		if clean == dest || strings.HasPrefix(clean, dest+"/") {
			if len(dest) > len(bestMount) {
				bestMount = dest
				bestSrc = m.Source
			}
		}
	}
	if bestMount == "" {
		return "", "", false, nil
	}

	var relPath string
	switch {
	case clean == bestMount:
		relPath = "."
	case strings.HasPrefix(clean, bestMount+"/"):
		relPath = strings.TrimPrefix(clean, bestMount+"/")
	default:
		return "", "", false, nil
	}

	hostRoot = filepath.Clean(bestSrc)
	joined := filepath.Join(hostRoot, filepath.FromSlash(relPath))
	joined = filepath.Clean(joined)
	if !pathWithinHostMount(hostRoot, joined) {
		return "", "", false, nil
	}
	return hostRoot, relPath, true, nil
}

func pathWithinHostMount(hostRoot, candidate string) bool {
	hostRoot = filepath.Clean(hostRoot)
	candidate = filepath.Clean(candidate)
	if candidate == hostRoot {
		return true
	}
	rel, err := filepath.Rel(hostRoot, candidate)
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// CopyTo copies from hostPath into containerPath; containerPath must fall under a bind mount from Create.
func (r *Runtime) CopyTo(ctx context.Context, id, hostPath, containerPath string) error {
	ctx = namespaces.WithNamespace(ctx, r.cfg.Namespace)
	c, err := r.cli.LoadContainer(ctx, id)
	if err != nil {
		return wrapContainerdErr(err)
	}
	spec, err := c.Spec(ctx)
	if err != nil {
		return wrapContainerdErr(err)
	}
	hostMount, rel, ok, err := resolveMountedPath(spec, containerPath)
	if err != nil {
		return err
	}
	if !ok {
		return output.ErrPathNotMounted
	}
	dst := filepath.Join(hostMount, filepath.FromSlash(rel))
	dst = filepath.Clean(dst)
	if !pathWithinHostMount(hostMount, dst) {
		return output.ErrPathNotMounted
	}
	return copyPathTree(hostPath, dst)
}

// CopyFrom copies from containerPath to hostPath; containerPath must be under a declared bind mount.
func (r *Runtime) CopyFrom(ctx context.Context, id, containerPath, hostPath string) error {
	ctx = namespaces.WithNamespace(ctx, r.cfg.Namespace)
	c, err := r.cli.LoadContainer(ctx, id)
	if err != nil {
		return wrapContainerdErr(err)
	}
	spec, err := c.Spec(ctx)
	if err != nil {
		return wrapContainerdErr(err)
	}
	hostMount, rel, ok, err := resolveMountedPath(spec, containerPath)
	if err != nil {
		return err
	}
	if !ok {
		return output.ErrPathNotMounted
	}
	src := filepath.Join(hostMount, filepath.FromSlash(rel))
	src = filepath.Clean(src)
	if !pathWithinHostMount(hostMount, src) {
		return output.ErrPathNotMounted
	}
	return copyPathTree(src, hostPath)
}

func copyPathTree(src, dst string) error {
	srcInfo, err := os.Lstat(src)
	if err != nil {
		return err
	}
	if srcInfo.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("refusing to copy symlink %q", src)
	}
	if srcInfo.IsDir() {
		return copyDirTree(src, dst, srcInfo.Mode().Perm())
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o750); err != nil {
		return err
	}
	return copyRegularFile(src, dst, srcInfo.Mode())
}

func copyRegularFile(src, dst string, mode fs.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	tmp := dst + ".tmp"
	out, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode.Perm()&0o777)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err := out.Close(); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	_ = os.Remove(dst)
	return os.Rename(tmp, dst)
}

func copyDirTree(srcRoot, dstRoot string, perm fs.FileMode) error {
	return filepath.WalkDir(srcRoot, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(srcRoot, p)
		if err != nil {
			return err
		}
		target := filepath.Join(dstRoot, rel)
		if d.IsDir() {
			return os.MkdirAll(target, perm)
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if info.Mode()&fs.ModeSymlink != 0 {
			return fmt.Errorf("refusing to copy symlink %q", p)
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o750); err != nil {
			return err
		}
		return copyRegularFile(p, target, info.Mode())
	})
}
