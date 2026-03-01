package fs

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"codara/core/lib/params"
	"codara/core/lib/tools"
)

var listDirIgnored = map[string]bool{
	".git": true, "node_modules": true, "__pycache__": true, ".DS_Store": true, "vendor": true,
}

func listDirectory(p map[string]interface{}) tools.Result {
	root := params.PStr(p, "path")
	if root == "" {
		root = "."
	}
	maxDepth := params.PInt(p, "depth", 3)
	if maxDepth > 10 {
		maxDepth = 10
	}
	var b strings.Builder
	_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		rel, _ := filepath.Rel(root, path)
		if rel == "." {
			b.WriteString(root + "/\n")
			return nil
		}
		depth := strings.Count(rel, string(os.PathSeparator))
		if depth >= maxDepth {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if listDirIgnored[d.Name()] {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		indent := strings.Repeat("  ", depth+1)
		name := d.Name()
		if d.IsDir() {
			name += "/"
		}
		b.WriteString(indent + name + "\n")
		return nil
	})
	return tools.Ok("list_directory", "%s", strings.TrimSuffix(b.String(), "\n"))
}
