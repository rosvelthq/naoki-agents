package main

// Guest list_dir. Keep behavior aligned with
// service/core/application/library/tools/namespaces/fs/listdir (walk.go / format.go):
// fields, chunk, items_count, check-ignore (incl. info/exclude), no descend into symlinks.

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"naokiagents/services/ecosystem"
)

const (
	listDirHardCap         = 1000
	listDirDefaultLim      = 25
	listDirDefaultChildLim = 5
	omittedCap             = 200

	kindFile = "file"
	kindDir  = "dir"

	sortName  = "name"
	sortMtime = "mtime"

	fieldPath       = "path"
	fieldKind       = "kind"
	fieldChildCount = "child_count"
	fieldReason     = "reason"
)

type listDirArgs struct {
	Path          string   `json:"path"`
	Depth         *int     `json:"depth"`
	Limit         *int     `json:"limit"`
	Offset        int      `json:"offset"`
	ChildLimit    *int     `json:"child_limit"`
	Pattern       string   `json:"pattern"`
	Sort          string   `json:"sort"`
	Kinds         []string `json:"kinds"`
	Fields        []string `json:"fields"`
	OmittedFields []string `json:"omitted_fields"`
	Recursive     bool     `json:"recursive"`
}

type childMeta struct {
	abs     string
	dir     bool
	symlink bool
	rel     string
	mtime   time.Time
}

type listedEntry struct {
	path       string
	kind       string
	childCount int
}

type listOpts struct {
	depth      int
	limit      int
	offset     int
	childLimit int
	pattern    *regexp.Regexp
	sort       string
	kinds      kindFilter
	fields     fieldSet
	omitted    omittedFieldSet
}

type kindFilter struct {
	file bool
	dir  bool
}

func (k kindFilter) allow(isDir bool) bool {
	if isDir {
		return k.dir
	}
	return k.file
}

func runListDir(raw json.RawMessage) (ecosystem.ToolResult, error) {
	var a listDirArgs
	if err := json.Unmarshal(raw, &a); err != nil {
		return ecosystem.ToolResult{OK: false, Error: "invalid arguments: " + err.Error()}, nil
	}
	root := strings.TrimSpace(a.Path)
	if root == "" {
		return ecosystem.ToolResult{OK: false, Error: "path: empty"}, nil
	}
	if !filepath.IsAbs(root) {
		return ecosystem.ToolResult{OK: false, Error: "path: must be absolute"}, nil
	}
	root = filepath.Clean(root)
	st, err := os.Stat(root)
	if err != nil {
		return ecosystem.ToolResult{OK: false, Error: fmt.Sprintf("path %q: %v", root, err)}, nil
	}
	if !st.IsDir() {
		return ecosystem.ToolResult{OK: false, Error: fmt.Sprintf("path %q: not a directory", root)}, nil
	}

	opts, err := resolveListOpts(a)
	if err != nil {
		return ecosystem.ToolResult{OK: false, Error: err.Error()}, nil
	}
	gitRoot, gitOK := detectGitRoot(root)

	base, omitted, err := listBase(root, gitOK, gitRoot, opts)
	if err != nil {
		return ecosystem.ToolResult{OK: false, Error: err.Error()}, nil
	}

	pageBase, hasMore := paginateChildren(base, opts.offset, opts.limit)
	itemsCount := len(base)

	listed := make([]listedEntry, 0, len(pageBase)*2)
	truncated := false
	for _, child := range pageBase {
		descend := child.dir && !child.symlink && opts.depth != 1
		if !descend {
			entry, derr := toListed(root, child, opts, gitOK, gitRoot)
			if derr != nil {
				omitted = appendOmitted(omitted, omittedEntry{path: child.rel, reason: "unreadable"})
				continue
			}
			listed = append(listed, entry)
			continue
		}
		extra, trunc, omitExtra, visCount, werr := walkDescendants(
			root, child.abs, 1, opts, gitOK, gitRoot, listDirHardCap-len(listed)-1,
		)
		if werr != nil {
			omitted = appendOmitted(omitted, omittedEntry{path: child.rel, reason: "unreadable"})
			continue
		}
		entry := listedEntry{path: child.rel, kind: kindDir}
		if opts.fields.childCount {
			entry.childCount = visCount
		}
		listed = append(listed, entry)
		omitted = appendOmittedAll(omitted, omitExtra)
		listed = append(listed, extra...)
		if trunc || len(listed) >= listDirHardCap {
			truncated = true
			listed = listed[:min(len(listed), listDirHardCap)]
			break
		}
	}

	sort.SliceStable(omitted, func(i, j int) bool {
		if omitted[i].path == omitted[j].path {
			return omitted[i].reason < omitted[j].reason
		}
		return omitted[i].path < omitted[j].path
	})

	return ecosystem.ToolResult{
		OK: true,
		Content: encodeTOON(listed, omitted, truncated, chunkMeta{
			Offset:     opts.offset,
			Limit:      opts.limit,
			HasMore:    hasMore,
			ChildLimit: opts.childLimit,
			ItemsCount: itemsCount,
		}, opts.fields, opts.omitted),
	}, nil
}

func toListed(root string, c childMeta, opts listOpts, gitOK bool, gitRoot string) (listedEntry, error) {
	e := listedEntry{path: c.rel, kind: kindFile, childCount: 0}
	if c.dir {
		e.kind = kindDir
		if opts.fields.childCount {
			n, err := countVisibleChildren(root, c.abs, opts, gitOK, gitRoot)
			if err != nil {
				return e, err
			}
			e.childCount = n
		}
	}
	return e, nil
}

func countVisibleChildren(root, abs string, opts listOpts, gitOK bool, gitRoot string) (int, error) {
	meta, _, err := readChildren(root, abs, gitOK, gitRoot)
	if err != nil {
		return 0, err
	}
	return len(filterVisible(meta, opts)), nil
}

func listBase(root string, gitOK bool, gitRoot string, opts listOpts) ([]childMeta, []omittedEntry, error) {
	meta, omitted, err := readChildren(root, root, gitOK, gitRoot)
	if err != nil {
		return nil, nil, err
	}
	visible := filterVisible(meta, opts)
	sortChildren(visible, opts.sort)
	return visible, omitted, nil
}

func readChildren(root, abs string, gitOK bool, gitRoot string) ([]childMeta, []omittedEntry, error) {
	entries, err := os.ReadDir(abs)
	if err != nil {
		return nil, nil, fmt.Errorf("readdir %q: %v", abs, err)
	}

	absPaths := make([]string, 0, len(entries))
	meta := make([]childMeta, 0, len(entries))
	for _, e := range entries {
		childAbs := filepath.Join(abs, e.Name())
		isDir := e.IsDir()
		isSymlink := e.Type()&os.ModeSymlink != 0
		var mtime time.Time
		if info, err := e.Info(); err == nil {
			mtime = info.ModTime()
		}
		if isSymlink {
			if fi, err := os.Stat(childAbs); err == nil {
				isDir = fi.IsDir()
				mtime = fi.ModTime()
			} else {
				isDir = false
			}
		}
		absPaths = append(absPaths, childAbs)
		meta = append(meta, childMeta{
			abs:     childAbs,
			dir:     isDir,
			symlink: isSymlink,
			rel:     displayPath(root, childAbs, isDir),
			mtime:   mtime,
		})
	}

	ignored := map[string]bool{}
	if gitOK {
		ignored = checkIgnored(gitRoot, absPaths)
	}

	var listed []childMeta
	var omitted []omittedEntry
	for _, child := range meta {
		base := filepath.Base(child.abs)
		if base == ".git" {
			omitted = appendOmitted(omitted, omittedEntry{path: child.rel, reason: "vcs"})
			continue
		}
		if ignored[child.abs] {
			omitted = appendOmitted(omitted, omittedEntry{path: child.rel, reason: "gitignored"})
			continue
		}
		listed = append(listed, child)
	}
	return listed, omitted, nil
}

func walkDescendants(
	root, abs string,
	currentLevel int,
	opts listOpts,
	gitOK bool,
	gitRoot string,
	budget int,
) (listed []listedEntry, truncated bool, omitted []omittedEntry, visibleCount int, err error) {
	if budget <= 0 {
		return nil, true, nil, 0, nil
	}
	meta, omitRead, err := readChildren(root, abs, gitOK, gitRoot)
	if err != nil {
		return nil, false, nil, 0, err
	}
	omitted = appendOmittedAll(omitted, omitRead)

	visible := filterVisible(meta, opts)
	sortChildren(visible, opts.sort)
	visibleCount = len(visible)

	if opts.childLimit > 0 && len(visible) > opts.childLimit {
		visible = visible[:opts.childLimit]
	}

	childLevel := currentLevel + 1
	for _, child := range visible {
		if len(listed) >= budget {
			return listed, true, omitted, visibleCount, nil
		}
		descend := child.dir && !child.symlink && (opts.depth < 0 || childLevel < opts.depth)
		if descend {
			extra, trunc, omitExtra, childVis, derr := walkDescendants(
				root, child.abs, childLevel, opts, gitOK, gitRoot, budget-len(listed)-1,
			)
			if derr != nil {
				omitted = appendOmitted(omitted, omittedEntry{path: child.rel, reason: "unreadable"})
				continue
			}
			entry := listedEntry{path: child.rel, kind: kindDir}
			if opts.fields.childCount {
				entry.childCount = childVis
			}
			listed = append(listed, entry)
			omitted = appendOmittedAll(omitted, omitExtra)
			listed = append(listed, extra...)
			if trunc || len(listed) >= budget {
				return listed, true, omitted, visibleCount, nil
			}
			continue
		}
		entry, derr := toListed(root, child, opts, gitOK, gitRoot)
		if derr != nil {
			omitted = appendOmitted(omitted, omittedEntry{path: child.rel, reason: "unreadable"})
			continue
		}
		listed = append(listed, entry)
	}
	return listed, false, omitted, visibleCount, nil
}

func filterVisible(in []childMeta, opts listOpts) []childMeta {
	out := make([]childMeta, 0, len(in))
	for _, c := range in {
		if !opts.kinds.allow(c.dir) {
			continue
		}
		if opts.pattern != nil {
			base := filepath.Base(strings.TrimSuffix(c.rel, "/"))
			if !opts.pattern.MatchString(c.rel) && !opts.pattern.MatchString(base) {
				continue
			}
		}
		out = append(out, c)
	}
	return out
}

func sortChildren(in []childMeta, mode string) {
	switch mode {
	case sortMtime:
		sort.SliceStable(in, func(i, j int) bool {
			if in[i].mtime.Equal(in[j].mtime) {
				return in[i].rel < in[j].rel
			}
			return in[i].mtime.After(in[j].mtime)
		})
	default:
		sort.SliceStable(in, func(i, j int) bool { return in[i].rel < in[j].rel })
	}
}

func resolveListOpts(a listDirArgs) (listOpts, error) {
	opts := listOpts{
		depth:      1,
		limit:      listDirDefaultLim,
		offset:     a.Offset,
		childLimit: listDirDefaultChildLim,
		sort:       sortName,
		kinds:      kindFilter{file: true, dir: true},
		fields:     fieldSet{},
		omitted:    omittedFieldSet{},
	}
	if a.Recursive {
		opts.depth = -1
	}
	if a.Depth != nil {
		opts.depth = *a.Depth
		if opts.depth == 0 {
			opts.depth = 1
		}
	}
	if a.Limit != nil {
		opts.limit = *a.Limit
	}
	if opts.limit <= 0 {
		opts.limit = listDirDefaultLim
	}
	if opts.limit > listDirHardCap {
		opts.limit = listDirHardCap
	}
	if a.ChildLimit != nil {
		opts.childLimit = *a.ChildLimit
	}
	if opts.childLimit <= 0 {
		opts.childLimit = listDirDefaultChildLim
	}
	if opts.childLimit > listDirHardCap {
		opts.childLimit = listDirHardCap
	}
	if opts.offset < 0 {
		opts.offset = 0
	}
	switch strings.ToLower(strings.TrimSpace(a.Sort)) {
	case "", sortName:
		opts.sort = sortName
	case sortMtime:
		opts.sort = sortMtime
	default:
		return listOpts{}, fmt.Errorf("sort: want %q or %q", sortName, sortMtime)
	}
	pat := strings.TrimSpace(a.Pattern)
	if pat != "" {
		re, err := regexp.Compile(pat)
		if err != nil {
			return listOpts{}, fmt.Errorf("pattern: %v", err)
		}
		opts.pattern = re
	}
	kinds, err := parseKinds(a.Kinds)
	if err != nil {
		return listOpts{}, err
	}
	opts.kinds = kinds
	fields, err := parseFields(a.Fields)
	if err != nil {
		return listOpts{}, err
	}
	opts.fields = fields
	omitted, err := parseOmittedFields(a.OmittedFields)
	if err != nil {
		return listOpts{}, err
	}
	opts.omitted = omitted
	return opts, nil
}

func parseKinds(in []string) (kindFilter, error) {
	if len(in) == 0 {
		return kindFilter{file: true, dir: true}, nil
	}
	var k kindFilter
	for _, raw := range in {
		switch strings.ToLower(strings.TrimSpace(raw)) {
		case kindFile:
			k.file = true
		case kindDir:
			k.dir = true
		default:
			return kindFilter{}, fmt.Errorf("kinds: want %q or %q", kindFile, kindDir)
		}
	}
	if !k.file && !k.dir {
		return kindFilter{}, fmt.Errorf("kinds: empty")
	}
	return k, nil
}

func parseFields(in []string) (fieldSet, error) {
	if len(in) == 0 {
		return fieldSet{}, nil
	}
	var f fieldSet
	seenPath := false
	for _, raw := range in {
		switch strings.ToLower(strings.TrimSpace(raw)) {
		case fieldPath:
			seenPath = true
		case fieldKind:
			f.kind = true
		case fieldChildCount:
			f.childCount = true
		default:
			return fieldSet{}, fmt.Errorf("fields: unknown %q (want path, kind, child_count)", raw)
		}
	}
	if !seenPath {
		return fieldSet{}, fmt.Errorf("fields: path is required")
	}
	return f, nil
}

func parseOmittedFields(in []string) (omittedFieldSet, error) {
	if len(in) == 0 {
		return omittedFieldSet{}, nil
	}
	var f omittedFieldSet
	seenPath := false
	for _, raw := range in {
		switch strings.ToLower(strings.TrimSpace(raw)) {
		case fieldPath:
			seenPath = true
		case fieldReason:
			f.reason = true
		default:
			return omittedFieldSet{}, fmt.Errorf("omitted_fields: unknown %q (want path, reason)", raw)
		}
	}
	if !seenPath {
		return omittedFieldSet{}, fmt.Errorf("omitted_fields: path is required")
	}
	return f, nil
}

func paginateChildren(children []childMeta, offset, limit int) (page []childMeta, hasMore bool) {
	if offset >= len(children) {
		return nil, false
	}
	end := offset + limit
	if end >= len(children) {
		return children[offset:], false
	}
	return children[offset:end], true
}

type omittedEntry struct {
	path   string
	reason string
}

func appendOmitted(dst []omittedEntry, e omittedEntry) []omittedEntry {
	if len(dst) >= omittedCap {
		return dst
	}
	return append(dst, e)
}

func appendOmittedAll(dst, extra []omittedEntry) []omittedEntry {
	for _, e := range extra {
		dst = appendOmitted(dst, e)
	}
	return dst
}

func displayPath(root, abs string, isDir bool) string {
	rel, err := filepath.Rel(root, abs)
	if err != nil || rel == "." {
		rel = filepath.Base(abs)
	}
	rel = filepath.ToSlash(rel)
	if isDir && !strings.HasSuffix(rel, "/") {
		rel += "/"
	}
	return rel
}

func detectGitRoot(start string) (string, bool) {
	cmd := exec.Command("git", "-C", start, "rev-parse", "--show-toplevel")
	out, err := cmd.Output()
	if err != nil {
		return "", false
	}
	root := strings.TrimSpace(string(out))
	if root == "" {
		return "", false
	}
	return filepath.Clean(root), true
}

// repoRelPath returns a path relative to the git worktree for check-ignore.
// Parents are EvalSymlink'd (macOS /var → /private/var) but the final path
// component is kept as-is so symlinks like .context → outside still match
// .gitignore / .git/info/exclude on the in-repo name.
func repoRelPath(gitRoot, abs string) (string, bool) {
	root := filepath.Clean(gitRoot)
	if resolved, err := filepath.EvalSymlinks(root); err == nil {
		root = resolved
	}
	parent := filepath.Dir(filepath.Clean(abs))
	if resolved, err := filepath.EvalSymlinks(parent); err == nil {
		parent = resolved
	}
	logical := filepath.Join(parent, filepath.Base(abs))
	rel, err := filepath.Rel(root, logical)
	if err != nil {
		return "", false
	}
	rel = filepath.ToSlash(rel)
	if rel == ".." || strings.HasPrefix(rel, "../") {
		return "", false
	}
	return rel, true
}

func checkIgnored(gitRoot string, absPaths []string) map[string]bool {
	out := make(map[string]bool, len(absPaths))
	if len(absPaths) == 0 {
		return out
	}
	// Respects .gitignore, $GIT_DIR/info/exclude, and global excludes via
	// `git check-ignore`. Paths stay in-repo (no EvalSymlinks on the leaf) so
	// worktree links like .context (listed in info/exclude) still match.
	args := []string{"-C", gitRoot, "check-ignore", "-z", "--stdin"}
	var stdin strings.Builder
	absByRel := make(map[string]string, len(absPaths))
	for _, p := range absPaths {
		rel, ok := repoRelPath(gitRoot, p)
		if !ok {
			continue
		}
		absByRel[rel] = p
		stdin.WriteString(rel)
		stdin.WriteByte(0)
	}
	if stdin.Len() == 0 {
		return out
	}
	cmd := exec.Command("git", args...)
	cmd.Stdin = strings.NewReader(stdin.String())
	raw, err := cmd.Output()
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok && ee.ExitCode() == 1 {
			return out
		}
		return out
	}
	for _, rel := range strings.Split(string(raw), "\x00") {
		rel = strings.TrimSpace(rel)
		if rel == "" {
			continue
		}
		if abs, ok := absByRel[rel]; ok {
			out[abs] = true
		}
	}
	return out
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
