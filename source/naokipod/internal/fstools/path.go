package fstools

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func resolvePath(root, target string, allowMissing bool) (string, string, error) {
	if !filepath.IsAbs(root) {
		return "", "", fmt.Errorf("root: must be absolute")
	}
	if !filepath.IsAbs(target) {
		return "", "", fmt.Errorf("path: must be absolute")
	}
	root = filepath.Clean(root)
	target = filepath.Clean(target)
	if !within(root, target) {
		return "", "", fmt.Errorf("path %q escapes root %q", target, root)
	}
	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", "", fmt.Errorf("root %q: %w", root, err)
	}
	ancestor := target
	var suffix []string
	for {
		_, statErr := os.Lstat(ancestor)
		if statErr == nil {
			break
		}
		if !os.IsNotExist(statErr) {
			return "", "", fmt.Errorf("path %q: %w", target, statErr)
		}
		if !allowMissing {
			return "", "", fmt.Errorf("path %q: not found", target)
		}
		parent := filepath.Dir(ancestor)
		if parent == ancestor {
			return "", "", fmt.Errorf("path %q: no existing ancestor", target)
		}
		suffix = append(suffix, filepath.Base(ancestor))
		ancestor = parent
	}
	realAncestor, err := filepath.EvalSymlinks(ancestor)
	if err != nil {
		return "", "", fmt.Errorf("path %q: %w", target, err)
	}
	resolved := realAncestor
	for i := len(suffix) - 1; i >= 0; i-- {
		resolved = filepath.Join(resolved, suffix[i])
	}
	resolved = filepath.Clean(resolved)
	if !within(realRoot, resolved) {
		return "", "", fmt.Errorf("path %q escapes root %q through a symlink", target, root)
	}
	rel, err := filepath.Rel(root, target)
	if err != nil {
		return "", "", fmt.Errorf("relative path: %w", err)
	}
	if rel == "." {
		rel = ""
	}
	return resolved, filepath.ToSlash(rel), nil
}

func within(root, target string) bool {
	rel, err := filepath.Rel(root, target)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func displayPath(rel string, dir bool) string {
	rel = filepath.ToSlash(rel)
	if rel == "" {
		return "."
	}
	if dir && !strings.HasSuffix(rel, "/") {
		return rel + "/"
	}
	return rel
}

func rejectSymlinkDirectory(path string) error {
	if !filepath.IsAbs(path) {
		return nil
	}
	info, err := os.Lstat(path)
	if err != nil || info.Mode()&os.ModeSymlink == 0 {
		return err
	}
	target, err := os.Stat(path)
	if err != nil {
		return err
	}
	if target.IsDir() {
		return fmt.Errorf("path %q: symlinked directories are not walked", path)
	}
	return nil
}

func cleanPath(path string) string { return filepath.Clean(path) }
