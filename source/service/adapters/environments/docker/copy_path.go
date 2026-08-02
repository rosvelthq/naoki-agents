package docker

import (
	"context"
	"fmt"
	"path"
	"strings"

	"github.com/docker/docker/api/types/container"
)

// CopyPath streams a directory tree from one container to another.
//
// Docker's copy API speaks tar in both directions, so the two halves are wired
// reader-to-writer: nothing lands on the API host's disk and the whole tree is
// never held in memory. A 2 GB node_modules costs time, not RAM.
//
// The destination path is emptied first. Docker's extract merges into whatever
// is already there, and a merge would leave files from the old tree that the
// source no longer has — a copy that is not a copy.
func (r *Runtime) CopyPath(ctx context.Context, srcID, dstID, dir string) error {
	clean := strings.TrimRight(strings.TrimSpace(dir), "/")
	if clean == "" || clean == "/" {
		return fmt.Errorf("docker: refusing to copy path %q", dir)
	}

	if err := r.clearDir(ctx, dstID, clean); err != nil {
		return err
	}

	reader, _, err := r.cli.CopyFromContainer(ctx, srcID, clean)
	if err != nil {
		return fmt.Errorf("copy from %s: %w", srcID, translateError(err))
	}
	defer reader.Close()

	// CopyFromContainer emits entries rooted at the directory's own name, so the
	// archive extracts into the parent — /workspace arrives as "workspace/...".
	if err := r.cli.CopyToContainer(ctx, dstID, path.Dir(clean), reader, container.CopyToContainerOptions{}); err != nil {
		return fmt.Errorf("copy to %s: %w", dstID, translateError(err))
	}
	return nil
}

// clearDir empties dir without removing it, so the destination keeps its mount
// and ownership.
func (r *Runtime) clearDir(ctx context.Context, id, dir string) error {
	script := fmt.Sprintf("rm -rf %s/* %s/.[!.]* %s/..?* 2>/dev/null || true", dir, dir, dir)
	res, err := r.Exec(ctx, id, []string{"/bin/sh", "-c", script}, "/")
	if err != nil {
		return fmt.Errorf("clear %s in %s: %w", dir, id, err)
	}
	if res.ExitCode != 0 {
		return fmt.Errorf("clear %s in %s: exit %d: %s", dir, id, res.ExitCode, strings.TrimSpace(res.Stderr))
	}
	return nil
}
