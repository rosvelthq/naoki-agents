package listdir

// Exec fallback for list_dir. Prefer GuestToolRunner → nkpod when available.
// Keep semantics aligned with source/naokipod/tool_list_dir.go.

import (
	"context"
	"fmt"
	"path"
	"regexp"
	"sort"
	"strings"
	"time"

	"naokiagents/service/core/application/library/tools/internal/core"
	"naokiagents/service/core/ports/output"
)

type omittedEntry struct {
	path   string
	reason string
}

const (
	reasonGitignored       = "gitignored"
	reasonVCS              = "vcs"
	reasonUnreadable       = "unreadable"
	omittedCap             = 200
	listDirDefaultLim      = 25
	listDirDefaultChildLim = 5

	kindFile = "file"
	kindDir  = "dir"

	sortName  = "name"
	sortMtime = "mtime"

	fieldPath       = "path"
	fieldKind       = "kind"
	fieldChildCount = "child_count"
	fieldReason     = "reason"
)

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

type listResult struct {
	listed    []listedEntry
	omitted   []omittedEntry
	truncated bool
	chunk     chunkMeta
}

type childEntry struct {
	abs     string
	dir     bool
	symlink bool
	rel     string
	mtime   time.Time
}

func collect(ctx context.Context, env output.Environment, abs string, opts listOpts) (listResult, error) {
	gitRoot, gitOK := detectGitRoot(ctx, env)

	base, omitted, err := listBase(ctx, env, abs, gitOK, gitRoot, opts)
	if err != nil {
		return listResult{}, err
	}
	pageBase, hasMore := paginateChildren(base, opts.offset, opts.limit)
	itemsCount := len(base)

	listed := make([]listedEntry, 0, len(pageBase)*2)
	truncated := false
	for _, child := range pageBase {
		descend := child.dir && !child.symlink && opts.depth != 1
		if !descend {
			entry, derr := toListed(ctx, env, abs, child, opts, gitOK, gitRoot)
			if derr != nil {
				omitted = appendOmitted(omitted, omittedEntry{path: child.rel, reason: reasonUnreadable})
				continue
			}
			listed = append(listed, entry)
			continue
		}
		extra, trunc, omitExtra, visCount, werr := walkDescendants(ctx, env, abs, child.abs, 1, opts, gitOK, gitRoot, listDirCap-len(listed)-1)
		if werr != nil {
			omitted = appendOmitted(omitted, omittedEntry{path: child.rel, reason: reasonUnreadable})
			continue
		}
		entry := listedEntry{path: child.rel, kind: kindDir}
		if opts.fields.childCount {
			entry.childCount = visCount
		}
		listed = append(listed, entry)
		omitted = appendOmittedAll(omitted, omitExtra)
		listed = append(listed, extra...)
		if trunc || len(listed) >= listDirCap {
			truncated = true
			if len(listed) > listDirCap {
				listed = listed[:listDirCap]
			}
			break
		}
	}

	sort.SliceStable(omitted, func(i, j int) bool {
		if omitted[i].path == omitted[j].path {
			return omitted[i].reason < omitted[j].reason
		}
		return omitted[i].path < omitted[j].path
	})

	return listResult{
		listed:    listed,
		omitted:   omitted,
		truncated: truncated,
		chunk: chunkMeta{
			Offset:     opts.offset,
			Limit:      opts.limit,
			HasMore:    hasMore,
			ChildLimit: opts.childLimit,
			ItemsCount: itemsCount,
		},
	}, nil
}

func toListed(ctx context.Context, env output.Environment, root string, c childEntry, opts listOpts, gitOK bool, gitRoot string) (listedEntry, error) {
	e := listedEntry{path: c.rel, kind: kindFile, childCount: 0}
	if c.dir {
		e.kind = kindDir
		if opts.fields.childCount {
			n, err := countVisibleChildren(ctx, env, root, c.abs, opts, gitOK, gitRoot)
			if err != nil {
				return e, err
			}
			e.childCount = n
		}
	}
	return e, nil
}

func countVisibleChildren(ctx context.Context, env output.Environment, root, abs string, opts listOpts, gitOK bool, gitRoot string) (int, error) {
	meta, _, err := readChildren(ctx, env, root, abs, gitOK, gitRoot)
	if err != nil {
		return 0, err
	}
	return len(filterVisible(meta, opts)), nil
}

func listBase(ctx context.Context, env output.Environment, root string, gitOK bool, gitRoot string, opts listOpts) ([]childEntry, []omittedEntry, error) {
	children, omitted, err := readChildren(ctx, env, root, root, gitOK, gitRoot)
	if err != nil {
		return nil, nil, err
	}
	visible := filterVisible(children, opts)
	sortChildren(visible, opts.sort)
	return visible, omitted, nil
}

func readChildren(ctx context.Context, env output.Environment, root, abs string, gitOK bool, gitRoot string) ([]childEntry, []omittedEntry, error) {
	children, err := listImmediate(ctx, env, abs)
	if err != nil {
		return nil, nil, err
	}
	for i := range children {
		children[i].rel = displayPath(root, children[i].abs, children[i].dir)
	}

	ignored := map[string]bool{}
	if gitOK {
		ignored = checkIgnored(ctx, env, gitRoot, absPaths(children))
	}

	var listed []childEntry
	var omitted []omittedEntry
	for _, child := range children {
		base := path.Base(child.abs)
		if base == ".git" {
			omitted = appendOmitted(omitted, omittedEntry{path: child.rel, reason: reasonVCS})
			continue
		}
		if ignored[child.abs] {
			omitted = appendOmitted(omitted, omittedEntry{path: child.rel, reason: reasonGitignored})
			continue
		}
		listed = append(listed, child)
	}
	return listed, omitted, nil
}

func walkDescendants(
	ctx context.Context,
	env output.Environment,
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
	children, omitRead, err := readChildren(ctx, env, root, abs, gitOK, gitRoot)
	if err != nil {
		return nil, false, nil, 0, err
	}
	omitted = appendOmittedAll(omitted, omitRead)

	visible := filterVisible(children, opts)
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
				ctx, env, root, child.abs, childLevel, opts, gitOK, gitRoot, budget-len(listed)-1,
			)
			if derr != nil {
				omitted = appendOmitted(omitted, omittedEntry{path: child.rel, reason: reasonUnreadable})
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
		entry, derr := toListed(ctx, env, root, child, opts, gitOK, gitRoot)
		if derr != nil {
			omitted = appendOmitted(omitted, omittedEntry{path: child.rel, reason: reasonUnreadable})
			continue
		}
		listed = append(listed, entry)
	}
	return listed, false, omitted, visibleCount, nil
}

func filterVisible(in []childEntry, opts listOpts) []childEntry {
	out := make([]childEntry, 0, len(in))
	for _, c := range in {
		if !opts.kinds.allow(c.dir) {
			continue
		}
		if opts.pattern != nil {
			base := path.Base(strings.TrimSuffix(c.rel, "/"))
			if !opts.pattern.MatchString(c.rel) && !opts.pattern.MatchString(base) {
				continue
			}
		}
		out = append(out, c)
	}
	return out
}

func sortChildren(in []childEntry, mode string) {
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

func resolveListOpts(depth *int, limit *int, offset int, childLimit *int, recursive bool, pattern, sortMode string, kinds, fields, omittedFields []string) (listOpts, error) {
	opts := listOpts{
		depth:      1,
		limit:      listDirDefaultLim,
		offset:     offset,
		childLimit: listDirDefaultChildLim,
		sort:       sortName,
		kinds:      kindFilter{file: true, dir: true},
	}
	if recursive {
		opts.depth = -1
	}
	if depth != nil {
		opts.depth = *depth
		if opts.depth == 0 {
			opts.depth = 1
		}
	}
	if limit != nil {
		opts.limit = *limit
	}
	if opts.limit <= 0 {
		opts.limit = listDirDefaultLim
	}
	if opts.limit > listDirCap {
		opts.limit = listDirCap
	}
	if childLimit != nil {
		opts.childLimit = *childLimit
	}
	if opts.childLimit <= 0 {
		opts.childLimit = listDirDefaultChildLim
	}
	if opts.childLimit > listDirCap {
		opts.childLimit = listDirCap
	}
	if opts.offset < 0 {
		opts.offset = 0
	}
	switch strings.ToLower(strings.TrimSpace(sortMode)) {
	case "", sortName:
		opts.sort = sortName
	case sortMtime:
		opts.sort = sortMtime
	default:
		return listOpts{}, fmt.Errorf("sort: want %q or %q", sortName, sortMtime)
	}
	pat := strings.TrimSpace(pattern)
	if pat != "" {
		re, err := regexp.Compile(pat)
		if err != nil {
			return listOpts{}, fmt.Errorf("pattern: %v", err)
		}
		opts.pattern = re
	}
	kf, err := parseKinds(kinds)
	if err != nil {
		return listOpts{}, err
	}
	opts.kinds = kf
	ff, err := parseFields(fields)
	if err != nil {
		return listOpts{}, err
	}
	opts.fields = ff
	of, err := parseOmittedFields(omittedFields)
	if err != nil {
		return listOpts{}, err
	}
	opts.omitted = of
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

func paginateChildren(children []childEntry, offset, limit int) (page []childEntry, hasMore bool) {
	if offset >= len(children) {
		return nil, false
	}
	end := offset + limit
	if end >= len(children) {
		return children[offset:], false
	}
	return children[offset:end], true
}

func absPaths(children []childEntry) []string {
	out := make([]string, len(children))
	for i, c := range children {
		out[i] = c.abs
	}
	return out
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
	rel := abs
	if root != "" && (abs == root || strings.HasPrefix(abs, root+"/")) {
		rel = strings.TrimPrefix(abs, root+"/")
		if abs == root {
			rel = "."
		}
	}
	if isDir && !strings.HasSuffix(rel, "/") {
		rel += "/"
	}
	return rel
}

func listImmediate(ctx context.Context, env output.Environment, dir string) ([]childEntry, error) {
	children, ok, err := listImmediateFind(ctx, env, dir)
	if err != nil {
		return nil, err
	}
	if ok {
		return enrichMtimes(ctx, env, children), nil
	}
	children, ok, err = listImmediateLS(ctx, env, dir)
	if err != nil {
		return nil, err
	}
	if ok {
		return enrichMtimes(ctx, env, children), nil
	}
	return nil, fmt.Errorf("no usable directory lister (find/ls) for %s", dir)
}

func enrichMtimes(ctx context.Context, env output.Environment, children []childEntry) []childEntry {
	if len(children) == 0 {
		return children
	}
	var b strings.Builder
	b.WriteString(`for f in`)
	for _, c := range children {
		b.WriteString(" '")
		b.WriteString(shellSingleQuote(c.abs))
		b.WriteString("'")
	}
	b.WriteString(`; do printf '%s %s\n' "$(stat -c %Y "$f" 2>/dev/null || echo 0)" "$f"; done`)
	res, err := env.Exec(ctx, []string{"sh", "-c", b.String()}, core.WorkspacePath)
	if err != nil || res.ExitCode != 0 || binaryMissing(res) {
		return children
	}
	byAbs := make(map[string]time.Time, len(children))
	for _, line := range splitLines(res.Stdout) {
		secStr, abs, ok := strings.Cut(line, " ")
		if !ok {
			continue
		}
		var sec int64
		if _, err := fmt.Sscan(secStr, &sec); err != nil {
			continue
		}
		byAbs[abs] = time.Unix(sec, 0)
	}
	for i := range children {
		if mt, ok := byAbs[children[i].abs]; ok {
			children[i].mtime = mt
		}
	}
	return children
}

func listImmediateFind(ctx context.Context, env output.Environment, dir string) ([]childEntry, bool, error) {
	dirRes, err := env.Exec(ctx, []string{"find", dir, "-mindepth", "1", "-maxdepth", "1", "-type", "d"}, core.WorkspacePath)
	if err != nil {
		return nil, false, err
	}
	if binaryMissing(dirRes) {
		return nil, false, nil
	}
	if dirRes.ExitCode != 0 {
		return nil, false, fmt.Errorf("find %s: exit %d: %s", dir, dirRes.ExitCode, strings.TrimSpace(dirRes.Stderr))
	}
	linkRes, err := env.Exec(ctx, []string{"find", dir, "-mindepth", "1", "-maxdepth", "1", "-type", "l"}, core.WorkspacePath)
	if err != nil {
		return nil, false, err
	}
	if binaryMissing(linkRes) {
		return nil, false, nil
	}
	if linkRes.ExitCode != 0 {
		return nil, false, fmt.Errorf("find %s: exit %d: %s", dir, linkRes.ExitCode, strings.TrimSpace(linkRes.Stderr))
	}
	fileRes, err := env.Exec(ctx, []string{"find", dir, "-mindepth", "1", "-maxdepth", "1", "!", "-type", "d", "!", "-type", "l"}, core.WorkspacePath)
	if err != nil {
		return nil, false, err
	}
	if binaryMissing(fileRes) {
		return nil, false, nil
	}
	if fileRes.ExitCode != 0 {
		return nil, false, fmt.Errorf("find %s: exit %d: %s", dir, fileRes.ExitCode, strings.TrimSpace(fileRes.Stderr))
	}

	var out []childEntry
	for _, p := range splitLines(dirRes.Stdout) {
		out = append(out, childEntry{abs: p, dir: true})
	}
	for _, p := range splitLines(linkRes.Stdout) {
		isDir := false
		st, err := env.Exec(ctx, []string{"sh", "-c", "test -d '" + shellSingleQuote(p) + "'"}, core.WorkspacePath)
		if err == nil && st.ExitCode == 0 {
			isDir = true
		}
		out = append(out, childEntry{abs: p, dir: isDir, symlink: true})
	}
	for _, p := range splitLines(fileRes.Stdout) {
		out = append(out, childEntry{abs: p, dir: false})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].abs < out[j].abs })
	return out, true, nil
}

func listImmediateLS(ctx context.Context, env output.Environment, dir string) ([]childEntry, bool, error) {
	res, err := env.Exec(ctx, []string{"ls", "-1A", dir}, core.WorkspacePath)
	if err != nil {
		return nil, false, err
	}
	if binaryMissing(res) {
		return nil, false, nil
	}
	if res.ExitCode != 0 {
		return nil, false, fmt.Errorf("ls %s: exit %d: %s", dir, res.ExitCode, strings.TrimSpace(res.Stderr))
	}
	names := splitLines(res.Stdout)
	if len(names) == 0 {
		return nil, true, nil
	}

	script := "dir='" + shellSingleQuote(dir) + "'; for f in " + shellJoinQuoted(names) + "; do " +
		`if [ -L "$dir/$f" ]; then if [ -d "$dir/$f" ]; then printf 'L%s\n' "$f"; else printf 'l%s\n' "$f"; fi; ` +
		`elif [ -d "$dir/$f" ]; then printf 'd%s\n' "$f"; else printf 'f%s\n' "$f"; fi; done`
	cls, err := env.Exec(ctx, []string{"sh", "-c", script}, core.WorkspacePath)
	if err != nil {
		return nil, false, err
	}
	if cls.ExitCode != 0 || binaryMissing(cls) {
		out := make([]childEntry, 0, len(names))
		for _, name := range names {
			out = append(out, childEntry{abs: path.Join(dir, name), dir: false})
		}
		return out, true, nil
	}

	var out []childEntry
	for _, line := range splitLines(cls.Stdout) {
		if len(line) < 2 {
			continue
		}
		name := line[1:]
		switch line[0] {
		case 'd':
			out = append(out, childEntry{abs: path.Join(dir, name), dir: true})
		case 'L':
			out = append(out, childEntry{abs: path.Join(dir, name), dir: true, symlink: true})
		case 'l':
			out = append(out, childEntry{abs: path.Join(dir, name), dir: false, symlink: true})
		default:
			out = append(out, childEntry{abs: path.Join(dir, name), dir: false})
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].abs < out[j].abs })
	return out, true, nil
}

func shellJoinQuoted(names []string) string {
	parts := make([]string, 0, len(names))
	for _, n := range names {
		parts = append(parts, "'"+shellSingleQuote(n)+"'")
	}
	return strings.Join(parts, " ")
}

func splitLines(stdout string) []string {
	stdout = strings.TrimRight(stdout, "\n")
	if stdout == "" {
		return nil
	}
	lines := strings.Split(stdout, "\n")
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line != "" {
			out = append(out, line)
		}
	}
	return out
}

func binaryMissing(res output.ExecResult) bool {
	if res.ExitCode == 0 {
		return false
	}
	low := strings.ToLower(res.Stderr + " " + res.Stdout)
	return strings.Contains(low, "not found") ||
		strings.Contains(low, "no such file") ||
		strings.Contains(low, "executable file not found") ||
		res.ExitCode == 127
}

func detectGitRoot(ctx context.Context, env output.Environment) (string, bool) {
	res, err := env.Exec(ctx, []string{"git", "-C", core.WorkspacePath, "rev-parse", "--show-toplevel"}, core.WorkspacePath)
	if err != nil || res.ExitCode != 0 || binaryMissing(res) {
		return "", false
	}
	root := strings.TrimSpace(res.Stdout)
	if root == "" {
		return "", false
	}
	return root, true
}

func checkIgnored(ctx context.Context, env output.Environment, gitRoot string, paths []string) map[string]bool {
	out := make(map[string]bool, len(paths))
	if len(paths) == 0 || gitRoot == "" {
		return out
	}
	relByAbs := make(map[string]string, len(paths))
	cmd := []string{"git", "-C", gitRoot, "check-ignore", "--"}
	for _, p := range paths {
		rel := p
		if strings.HasPrefix(p, gitRoot+"/") {
			rel = strings.TrimPrefix(p, gitRoot+"/")
		} else if p == gitRoot {
			rel = "."
		}
		relByAbs[p] = rel
		cmd = append(cmd, rel)
	}
	res, err := env.Exec(ctx, cmd, core.WorkspacePath)
	if err != nil || binaryMissing(res) {
		return out
	}
	if res.ExitCode != 0 && res.ExitCode != 1 {
		return out
	}
	ignoredRel := map[string]bool{}
	for _, line := range splitLines(res.Stdout) {
		ignoredRel[line] = true
	}
	for abs, rel := range relByAbs {
		if ignoredRel[rel] {
			out[abs] = true
		}
	}
	return out
}
