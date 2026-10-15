package fstools

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"
)

type findArgs struct {
	Root    string `json:"root"`
	Pattern string `json:"pattern"`
	Path    string `json:"path"`
	Limit   *int   `json:"limit"`
	Offset  int    `json:"offset"`
	Sort    string `json:"sort"`
}

func FindFiles(ctx context.Context, raw json.RawMessage) (string, error) {
	var args findArgs
	if err := decode(raw, &args); err != nil {
		return "", err
	}
	if strings.TrimSpace(args.Pattern) == "" {
		return "", fmt.Errorf("pattern: empty")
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
	start, _, err = resolvePath(args.Root, start, false)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(start)
	if err != nil || !info.IsDir() {
		return "", fmt.Errorf("path %q: not a directory", args.Path)
	}
	patterns, err := compileGlob(args.Pattern)
	if err != nil {
		return "", err
	}
	limit := intArg(args.Limit, 100, 1, 1000)
	if args.Offset < 0 {
		return "", fmt.Errorf("offset: must be at least 0")
	}
	sortMode := strings.TrimSpace(args.Sort)
	if sortMode == "" {
		sortMode = "mtime"
	}
	if sortMode != "mtime" && sortMode != "name" {
		return "", fmt.Errorf(`sort: must be "mtime" or "name"`)
	}
	walked := walkFiles(ctx, root, start)
	var matches []walkFile
	for _, file := range walked.files {
		if matchGlobs(patterns, file.rel) {
			matches = append(matches, file)
		}
	}
	if sortMode == "mtime" {
		sort.SliceStable(matches, func(i, j int) bool {
			if matches[i].mtime.Equal(matches[j].mtime) {
				return matches[i].rel < matches[j].rel
			}
			return matches[i].mtime.After(matches[j].mtime)
		})
	}
	total := len(matches)
	startAt := min(args.Offset, total)
	end := min(startAt+limit, total)
	page := matches[startAt:end]
	hasMore := end < total
	var b strings.Builder
	fmt.Fprintf(&b, "files[%d,]{path}:\n", len(page))
	for _, file := range page {
		fmt.Fprintf(&b, "  %s\n", toonString(file.rel))
	}
	fmt.Fprintf(&b, "total: %d · has_more: %s", total, boolText(hasMore))
	if hasMore {
		fmt.Fprintf(&b, " · next: offset=%d", end)
	}
	if line := omittedLine(walked.omitted); line != "" {
		b.WriteByte('\n')
		b.WriteString(line)
	}
	if walked.partial {
		fmt.Fprintf(&b, "\npartial: true · reason: %s", walked.reason)
	}
	return b.String(), nil
}

func intArg(value *int, fallback, low, high int) int {
	if value == nil {
		return fallback
	}
	if *value < low {
		return low
	}
	if *value > high {
		return high
	}
	return *value
}
