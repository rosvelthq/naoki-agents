package fs

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/bmatcuk/doublestar/v4"

	"codara/core/domain"
)

const findMaxFiles = 200

func findFiles(p map[string]interface{}) domain.ToolResult {
	pattern := domain.PStr(p, "pattern")
	root := domain.PStr(p, "path")
	if root == "" {
		root = "."
	}
	// doublestar expects pattern relative to the FS root (e.g. "**/*.go").
	pat := strings.TrimPrefix(filepath.ToSlash(pattern), "./")
	var matches []string
	err := doublestar.GlobWalk(os.DirFS(root), pat, func(path string, d fs.DirEntry) error {
		if !d.IsDir() && len(matches) < findMaxFiles {
			matches = append(matches, filepath.Join(root, filepath.FromSlash(path)))
		}
		return nil
	}, doublestar.WithFilesOnly())
	if err != nil {
		return domain.Fail("find_files", "glob: %v", err)
	}
	if len(matches) == 0 {
		return domain.Ok("find_files", "no files matching %q", pattern)
	}
	out := strings.Join(matches, "\n")
	if len(matches) >= findMaxFiles {
		out += "\n... truncated (" + fmt.Sprint(len(matches)) + " total)"
	}
	return domain.Ok("find_files", "%s", out)
}
