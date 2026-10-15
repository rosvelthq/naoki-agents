package fstools

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

type editSpec struct {
	OldText    string `json:"old_text"`
	NewText    string `json:"new_text"`
	ReplaceAll bool   `json:"replace_all"`
}

type editArgs struct {
	Root                string     `json:"root"`
	Reader              string     `json:"reader"`
	Path                string     `json:"path"`
	OldText             string     `json:"old_text"`
	NewText             string     `json:"new_text"`
	ReplaceAll          bool       `json:"replace_all"`
	ExpectedOccurrences int        `json:"expected_occurrences"`
	Edits               []editSpec `json:"edits"`
}

type changeRegion struct {
	start int
	end   int
}

func EditFile(_ context.Context, raw json.RawMessage) (string, error) {
	var args editArgs
	if err := decode(raw, &args); err != nil {
		return "", err
	}
	abs, rel, err := resolvePath(args.Root, args.Path, false)
	if err != nil {
		return "", err
	}
	unlock := lockPath(abs)
	defer unlock()
	info, err := os.Stat(abs)
	if err != nil {
		return "", err
	}
	if info.IsDir() {
		return "", fmt.Errorf("path %q: is a directory", rel)
	}
	data, err := os.ReadFile(abs)
	if err != nil {
		return "", err
	}
	if guardErr := checkStaleWrite(args.Reader, abs, rel, stateForContent(data), false); guardErr != nil {
		return "", guardErr
	}
	original := string(data)
	edits := append([]editSpec{}, args.Edits...)
	if len(edits) == 0 {
		edits = []editSpec{{OldText: args.OldText, NewText: args.NewText, ReplaceAll: args.ReplaceAll}}
	}
	if len(edits) == 0 {
		return "", fmt.Errorf("edits: empty")
	}
	updated := original
	totalReplacements := 0
	var regions []changeRegion
	for i, edit := range edits {
		if edit.OldText == "" {
			return "", fmt.Errorf("edit %d: old_text cannot be empty", i+1)
		}
		matches := strings.Count(updated, edit.OldText)
		if matches == 0 {
			return "", fmt.Errorf("no exact match for old_text\n%s", closestRegion(updated, edit.OldText))
		}
		if len(args.Edits) == 0 && args.ExpectedOccurrences > 0 && matches != args.ExpectedOccurrences {
			return "", fmt.Errorf("expected %d occurrences, found %d", args.ExpectedOccurrences, matches)
		}
		if !edit.ReplaceAll && ((len(args.Edits) == 0 && args.ExpectedOccurrences == 0 && matches > 1) || (len(args.Edits) > 0 && matches > 1)) {
			return "", fmt.Errorf("matched %d occurrences at lines %s; pass expected_occurrences or set replace_all=true", matches, occurrenceLines(updated, edit.OldText))
		}
		indexes := occurrenceIndexes(updated, edit.OldText)
		count := 1
		if edit.ReplaceAll {
			count = matches
		}
		for _, index := range indexes[:count] {
			start := lineAt(updated, index)
			end := start + max(0, countLines(edit.NewText)-1)
			regions = append(regions, changeRegion{start: start, end: end})
		}
		updated = strings.Replace(updated, edit.OldText, edit.NewText, count)
		totalReplacements += count
	}
	if err := atomicWrite(abs, []byte(updated), info.Mode().Perm()); err != nil {
		return "", err
	}
	staleReads.put(args.Reader, abs, stateForContent([]byte(updated)))
	lines := regionSummary(regions)
	var b strings.Builder
	fmt.Fprintf(&b, "edited %s · %d replacements · lines %s", rel, totalReplacements, lines)
	if len(regions) > 0 {
		preview := numberedRegion(updated, regions[0].start, 20)
		if preview != "" {
			b.WriteByte('\n')
			b.WriteString(preview)
		}
	}
	return b.String(), nil
}

func occurrenceIndexes(content, needle string) []int {
	var out []int
	for offset := 0; ; {
		index := strings.Index(content[offset:], needle)
		if index < 0 {
			return out
		}
		index += offset
		out = append(out, index)
		offset = index + len(needle)
	}
}

func occurrenceLines(content, needle string) string {
	indexes := occurrenceIndexes(content, needle)
	lines := make([]string, 0, len(indexes))
	for _, index := range indexes {
		lines = append(lines, fmt.Sprintf("%d", lineAt(content, index)))
	}
	return strings.Join(lines, ", ")
}

func lineAt(content string, index int) int { return strings.Count(content[:index], "\n") + 1 }

func regionSummary(regions []changeRegion) string {
	var values []string
	for _, region := range regions {
		if region.end > region.start {
			values = append(values, fmt.Sprintf("%d-%d", region.start, region.end))
		} else {
			values = append(values, fmt.Sprintf("%d", region.start))
		}
	}
	return strings.Join(values, ", ")
}

func numberedRegion(content string, start, limit int) string {
	lines := strings.Split(content, "\n")
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	if len(lines) == 0 {
		return ""
	}
	from := max(1, start-2)
	to := min(len(lines), from+limit-1)
	var b strings.Builder
	for line := from; line <= to; line++ {
		fmt.Fprintf(&b, "%6d\t%s\n", line, truncateRunes(lines[line-1], 2000))
	}
	return strings.TrimRight(b.String(), "\n")
}

func closestRegion(content, oldText string) string {
	lines := strings.Split(content, "\n")
	oldLines := strings.Split(oldText, "\n")
	window := max(1, len(oldLines))
	want := normalizeWhitespace(oldText)
	for i := 0; i+window <= len(lines); i++ {
		candidate := strings.Join(lines[i:i+window], "\n")
		if normalizeWhitespace(candidate) == want {
			return "closest region (whitespace differs):\n" + numberedSlice(lines, i, min(window, 12))
		}
	}
	bestAt, bestScore := 0, int(^uint(0)>>1)
	for i := 0; i < len(lines); i++ {
		end := min(len(lines), i+window)
		score := levenshtein(want, normalizeWhitespace(strings.Join(lines[i:end], "\n")))
		if score < bestScore {
			bestAt, bestScore = i, score
		}
	}
	return "closest region:\n" + numberedSlice(lines, bestAt, min(window, 12))
}

func normalizeWhitespace(s string) string { return strings.Join(strings.Fields(s), " ") }

func numberedSlice(lines []string, start, count int) string {
	end := min(len(lines), start+count)
	var b strings.Builder
	for i := start; i < end; i++ {
		fmt.Fprintf(&b, "%6d\t%s\n", i+1, truncateRunes(lines[i], 2000))
	}
	return strings.TrimRight(b.String(), "\n")
}
