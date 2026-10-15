package fstools

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"sort"
	"strings"
	"time"
)

type grepArgs struct {
	Root       string   `json:"root"`
	Pattern    string   `json:"pattern"`
	Patterns   []string `json:"patterns"`
	Path       string   `json:"path"`
	Literal    bool     `json:"literal"`
	IgnoreCase *bool    `json:"ignore_case"`
	Mode       string   `json:"mode"`
	Context    int      `json:"context"`
	Include    string   `json:"include"`
	Glob       string   `json:"glob"`
	Exclude    string   `json:"exclude"`
	Limit      *int     `json:"limit"`
	Offset     int      `json:"offset"`
}

type grepMatch struct {
	file string
	line int
	text string
}

type grepFile struct {
	file  walkFile
	lines []string
}

func Grep(ctx context.Context, raw json.RawMessage) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	var args grepArgs
	if err := decode(raw, &args); err != nil {
		return "", err
	}
	patterns := args.Patterns
	if args.Pattern != "" {
		if len(patterns) > 0 {
			return "", fmt.Errorf("use pattern or patterns, not both")
		}
		patterns = []string{args.Pattern}
	}
	if len(patterns) == 0 {
		return "", fmt.Errorf("pattern: empty")
	}
	if len(patterns) > 5 {
		return "", fmt.Errorf("patterns: maximum is 5")
	}
	ignoreCase := args.IgnoreCase == nil || *args.IgnoreCase
	mode := strings.TrimSpace(args.Mode)
	if mode == "" {
		mode = "lines"
	}
	if mode != "lines" && mode != "files" && mode != "count" {
		return "", fmt.Errorf(`mode: must be "lines", "files", or "count"`)
	}
	if args.Context < 0 || args.Context > 5 {
		return "", fmt.Errorf("context: must be between 0 and 5")
	}
	if args.Offset < 0 {
		return "", fmt.Errorf("offset: must be at least 0")
	}
	limit := intArg(args.Limit, 50, 1, 500)
	compiled := make([]*regexp.Regexp, 0, len(patterns))
	for _, pattern := range patterns {
		expr := pattern
		if args.Literal {
			expr = regexp.QuoteMeta(expr)
		}
		if ignoreCase {
			expr = "(?i)" + expr
		}
		re, err := regexp.Compile(expr)
		if err != nil {
			return "", fmt.Errorf("invalid regex %q: %v; use \"literal\": true to search exact text", pattern, err)
		}
		compiled = append(compiled, re)
	}
	root, _, err := resolvePath(args.Root, args.Root, false)
	if err != nil {
		return "", err
	}
	start := args.Path
	if start == "" {
		start = args.Root
	}
	if cleanPath(start) != cleanPath(args.Root) {
		if err := rejectSymlinkDirectory(start); err != nil {
			return "", err
		}
	}
	start, startRel, err := resolvePath(args.Root, start, false)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(start)
	if err != nil {
		return "", fmt.Errorf("path %q: %w", args.Path, err)
	}
	includeRaw := args.Include
	if strings.TrimSpace(includeRaw) == "" {
		includeRaw = args.Glob
	}
	var includes, excludes []globPattern
	for _, rawGlob := range splitGlobs(includeRaw) {
		items, compileErr := compileGlob(rawGlob)
		if compileErr != nil {
			return "", compileErr
		}
		includes = append(includes, items...)
	}
	for _, rawGlob := range splitGlobs(args.Exclude) {
		items, compileErr := compileGlob(rawGlob)
		if compileErr != nil {
			return "", compileErr
		}
		excludes = append(excludes, items...)
	}
	var walked walkResult
	if info.IsDir() {
		walked = walkFiles(ctx, root, start)
	} else {
		_, rel, resolveErr := resolvePath(args.Root, args.Path, false)
		if resolveErr != nil {
			return "", resolveErr
		}
		walked.files = []walkFile{{abs: start, rel: rel, size: info.Size(), mtime: info.ModTime()}}
	}
	files, binaries, large, searchPartial := readableSearchFiles(ctx, walked.files, includes, excludes)
	if searchPartial && !walked.partial {
		walked.partial = true
		walked.reason = ctx.Err().Error()
	}
	var b strings.Builder
	for i, pattern := range patterns {
		if len(patterns) > 1 {
			if i > 0 {
				b.WriteString("\n\n")
			}
			fmt.Fprintf(&b, "## %q\n", pattern)
		}
		section := grepOne(files, compiled[i], mode, args.Context, args.Offset, limit, ignoreCase, pattern, displayPath(startRel, info.IsDir()), args.Path != "")
		b.WriteString(section)
	}
	if binaries > 0 || large > 0 {
		fmt.Fprintf(&b, "\nskipped: %d binary, %d large", binaries, large)
	}
	if line := omittedLine(walked.omitted); line != "" {
		b.WriteByte('\n')
		b.WriteString(line)
	}
	if walked.partial {
		fmt.Fprintf(&b, "\npartial: true · reason: %s", walked.reason)
	}
	return strings.TrimSpace(b.String()), nil
}

func readableSearchFiles(ctx context.Context, files []walkFile, includes, excludes []globPattern) ([]grepFile, int, int, bool) {
	var out []grepFile
	binaries, large := 0, 0
	for _, file := range files {
		if ctx.Err() != nil {
			return out, binaries, large, true
		}
		if len(includes) > 0 && !matchGlobs(includes, file.rel) || len(excludes) > 0 && matchGlobs(excludes, file.rel) {
			continue
		}
		if file.size > searchFileLimit {
			large++
			continue
		}
		data, err := os.ReadFile(file.abs)
		if err != nil {
			continue
		}
		probe := data
		if len(probe) > 8192 {
			probe = probe[:8192]
		}
		if bytes.IndexByte(probe, 0) >= 0 {
			binaries++
			continue
		}
		out = append(out, grepFile{file: file, lines: splitLines(data)})
	}
	return out, binaries, large, false
}

func splitLines(data []byte) []string {
	scanner := bufio.NewScanner(bytes.NewReader(data))
	scanner.Buffer(make([]byte, 64*1024), searchFileLimit+1)
	var lines []string
	for scanner.Scan() {
		lines = append(lines, strings.TrimSuffix(scanner.Text(), "\r"))
	}
	return lines
}

func grepOne(files []grepFile, re *regexp.Regexp, mode string, contextLines, offset, limit int, ignoreCase bool, pattern, scope string, hadPath bool) string {
	var matches []grepMatch
	counts := map[string]int{}
	fileByName := map[string]grepFile{}
	for _, file := range files {
		fileByName[file.file.rel] = file
		for i, line := range file.lines {
			if re.MatchString(line) {
				matches = append(matches, grepMatch{file: file.file.rel, line: i + 1, text: line})
				counts[file.file.rel]++
			}
		}
	}
	flag := ""
	if ignoreCase {
		flag = " · ignore_case"
	}
	if len(matches) == 0 {
		msg := fmt.Sprintf("no matches for %q in %s · searched %d files%s", pattern, scope, len(files), flag)
		if hadPath {
			msg += " · try without path"
		}
		return msg
	}
	var b strings.Builder
	switch mode {
	case "files":
		var paths []string
		for path := range counts {
			paths = append(paths, path)
		}
		sort.Strings(paths)
		start, end := pageBounds(len(paths), offset, limit)
		for _, path := range paths[start:end] {
			b.WriteString(path)
			b.WriteByte('\n')
		}
		writeMatchSummary(&b, len(matches), len(paths), end < len(paths), end, flag)
	case "count":
		var paths []string
		for path := range counts {
			paths = append(paths, path)
		}
		sort.Strings(paths)
		start, end := pageBounds(len(paths), offset, limit)
		fmt.Fprintf(&b, "counts[%d,]{path,count}:\n", end-start)
		for _, path := range paths[start:end] {
			fmt.Fprintf(&b, "  %s,%d\n", toonString(path), counts[path])
		}
		writeMatchSummary(&b, len(matches), len(paths), end < len(paths), end, flag)
	default:
		start, end := pageBounds(len(matches), offset, limit)
		selected := matches[start:end]
		grouped := map[string][]grepMatch{}
		var order []string
		for _, match := range selected {
			if _, ok := grouped[match.file]; !ok {
				order = append(order, match.file)
			}
			grouped[match.file] = append(grouped[match.file], match)
		}
		for _, path := range order {
			b.WriteString(path)
			b.WriteByte('\n')
			lines := fileByName[path].lines
			wanted := map[int]bool{}
			matched := map[int]bool{}
			for _, match := range grouped[path] {
				matched[match.line] = true
				for line := max(1, match.line-contextLines); line <= min(len(lines), match.line+contextLines); line++ {
					wanted[line] = true
				}
			}
			var nums []int
			for line := range wanted {
				nums = append(nums, line)
			}
			sort.Ints(nums)
			for _, line := range nums {
				sep := "-"
				if matched[line] {
					sep = ":"
				}
				fmt.Fprintf(&b, "  %d%s %s\n", line, sep, truncateRunes(lines[line-1], 300))
			}
		}
		writeMatchSummary(&b, len(matches), len(counts), end < len(matches), end, flag)
	}
	return strings.TrimRight(b.String(), "\n")
}

func pageBounds(total, offset, limit int) (int, int) {
	start := min(offset, total)
	return start, min(start+limit, total)
}

func writeMatchSummary(b *strings.Builder, matches, files int, hasMore bool, next int, flag string) {
	fmt.Fprintf(b, "matches: %d · files: %d%s · has_more: %s", matches, files, flag, boolText(hasMore))
	if hasMore {
		fmt.Fprintf(b, " · next: offset=%d", next)
	}
}
