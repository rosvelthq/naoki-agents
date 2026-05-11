package fs

import (
	"bufio"
	"context"
	"os"
	"path/filepath"
	"strings"
)

// defaultSkipDirs are directories always excluded from walks.
var defaultSkipDirs = map[string]bool{
	".git":         true,
	".worktrees":   true,
	"node_modules": true,
	"vendor":       true,
	".venv":        true,
	"__pycache__":  true,
	".next":        true,
	".terraform":   true,
}

type ignoreRule struct {
	pattern  string
	negated  bool
	dirOnly  bool
	hasSlash bool   // pattern contains "/" → match against full relPath
	basePath string // directory the .gitignore lives in (relative to root)
}

// IgnoreFilter evaluates whether paths should be skipped during walks.
type IgnoreFilter struct {
	root     string
	excludes []string // extra regex-style exclude patterns from the caller
	rules    []ignoreRule
}

// NewIgnoreFilter creates a filter rooted at root. It parses the root .gitignore
// if present and stores any extra exclude patterns.
func NewIgnoreFilter(root string, excludes []string) *IgnoreFilter {
	f := &IgnoreFilter{root: root, excludes: excludes}
	f.rules = parseGitignore(filepath.Join(root, ".gitignore"), "")
	return f
}

// EnterDir should be called when the walker enters a directory. It lazily
// parses any .gitignore found in that directory.
func (f *IgnoreFilter) EnterDir(dir string) {
	rel, err := filepath.Rel(f.root, dir)
	if err != nil || rel == "." {
		return
	}
	gi := filepath.Join(dir, ".gitignore")
	rules := parseGitignore(gi, rel)
	f.rules = append(f.rules, rules...)
}

// ShouldSkipDir returns true if the directory should be skipped entirely.
func (f *IgnoreFilter) ShouldSkipDir(name string, relPath string) bool {
	if defaultSkipDirs[name] {
		return true
	}
	return f.matchesExclude(relPath) || f.matchesGitignore(relPath, true)
}

// ShouldSkipFile returns true if the file should be skipped.
func (f *IgnoreFilter) ShouldSkipFile(name string, relPath string) bool {
	return f.matchesExclude(relPath) || f.matchesGitignore(relPath, false)
}

func (f *IgnoreFilter) matchesExclude(relPath string) bool {
	for _, ex := range f.excludes {
		// Simple substring/glob matching for exclude patterns.
		if matchPattern(ex, relPath) || matchPattern(ex, filepath.Base(relPath)) {
			return true
		}
	}
	return false
}

func (f *IgnoreFilter) matchesGitignore(relPath string, isDir bool) bool {
	matched := false
	for _, r := range f.rules {
		if r.dirOnly && !isDir {
			continue
		}

		// Rules from subdirectory .gitignore files only apply under that directory.
		if r.basePath != "" && !strings.HasPrefix(relPath, r.basePath+"/") {
			continue
		}

		var target string
		if r.hasSlash {
			target = relPath
			if r.basePath != "" {
				target = strings.TrimPrefix(relPath, r.basePath+"/")
			}
		} else {
			target = filepath.Base(relPath)
		}

		if matchPattern(r.pattern, target) {
			matched = !r.negated
		}
	}
	return matched
}

// walkWithFilter walks the file tree rooted at startPath using an IgnoreFilter
// built from root. The visitor receives absolute path, relative path, and DirEntry.
func walkWithFilter(root, startPath string, excludes []string, ctx context.Context,
	visitor func(path, relPath string, d os.DirEntry) error) error {

	filter := NewIgnoreFilter(root, excludes)

	return filepath.WalkDir(startPath, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil // skip errors
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}

		relPath, _ := filepath.Rel(root, path)

		if d.IsDir() {
			if path != startPath && filter.ShouldSkipDir(d.Name(), relPath) {
				return filepath.SkipDir
			}
			filter.EnterDir(path)
			return nil
		}

		if filter.ShouldSkipFile(d.Name(), relPath) {
			return nil
		}

		return visitor(path, relPath, d)
	})
}

// parseGitignore reads a .gitignore file and returns parsed rules.
// basePath is the directory of the .gitignore relative to root ("" for root).
func parseGitignore(path, basePath string) []ignoreRule {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()

	var rules []ignoreRule
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := scanner.Text()
		// Trim trailing whitespace (but not leading, which is significant in gitignore).
		line = strings.TrimRight(line, " \t")
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		r := ignoreRule{basePath: basePath}

		if strings.HasPrefix(line, "!") {
			r.negated = true
			line = line[1:]
		}

		if strings.HasSuffix(line, "/") {
			r.dirOnly = true
			line = strings.TrimSuffix(line, "/")
		}

		// A pattern with "/" (other than trailing, already stripped) matches
		// against the full relative path; otherwise it matches basename only.
		r.hasSlash = strings.Contains(line, "/")

		// Leading "/" anchors to the gitignore's directory.
		line = strings.TrimPrefix(line, "/")

		r.pattern = line
		rules = append(rules, r)
	}
	return rules
}

// matchPattern matches a gitignore-style pattern against a path.
// It handles ** globs by expanding them.
func matchPattern(pattern, name string) bool {
	// Handle ** patterns
	if strings.Contains(pattern, "**") {
		return matchDoublestar(pattern, name)
	}
	matched, _ := filepath.Match(pattern, name)
	return matched
}

// matchDoublestar handles patterns containing **.
func matchDoublestar(pattern, name string) bool {
	// **/foo — matches foo at any depth
	if strings.HasPrefix(pattern, "**/") {
		rest := pattern[3:]
		// Match against the name itself and any suffix of path segments.
		if matchPattern(rest, name) {
			return true
		}
		parts := strings.Split(name, "/")
		for i := range parts {
			sub := strings.Join(parts[i:], "/")
			if matchPattern(rest, sub) {
				return true
			}
		}
		return false
	}

	// foo/** — matches everything under foo
	if strings.HasSuffix(pattern, "/**") {
		prefix := pattern[:len(pattern)-3]
		return name == prefix || strings.HasPrefix(name, prefix+"/")
	}

	// foo/**/bar — matches foo/bar, foo/x/bar, foo/x/y/bar, etc.
	if idx := strings.Index(pattern, "/**/"); idx >= 0 {
		prefix := pattern[:idx]
		suffix := pattern[idx+4:]
		if !strings.HasPrefix(name, prefix+"/") && name != prefix {
			return false
		}
		rest := strings.TrimPrefix(name, prefix+"/")
		// Direct match: foo/bar
		if matchPattern(suffix, rest) {
			return true
		}
		// Match with intermediate segments
		parts := strings.Split(rest, "/")
		for i := range parts {
			sub := strings.Join(parts[i:], "/")
			if matchPattern(suffix, sub) {
				return true
			}
		}
		return false
	}

	// Fallback: replace ** with * for simple matching
	simple := strings.ReplaceAll(pattern, "**", "*")
	matched, _ := filepath.Match(simple, name)
	return matched
}

// parseExcludes splits a comma-separated exclude string into a slice.
func parseExcludes(s string) []string {
	if s == "" {
		return nil
	}
	parts := strings.Split(s, ",")
	result := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			result = append(result, p)
		}
	}
	return result
}
