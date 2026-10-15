package fstools

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const responseLimit = 64 * 1024

type readArgs struct {
	Root   string   `json:"root"`
	Reader string   `json:"reader"`
	Path   string   `json:"path"`
	Paths  []string `json:"paths"`
	Offset *int     `json:"offset"`
	Limit  *int     `json:"limit"`
}

func ReadFile(ctx context.Context, raw json.RawMessage) (string, error) {
	var args readArgs
	if err := decode(raw, &args); err != nil {
		return "", err
	}
	paths := append([]string{}, args.Paths...)
	if args.Path != "" {
		if len(paths) > 0 {
			return "", fmt.Errorf("use path or paths, not both")
		}
		paths = []string{args.Path}
	}
	if len(paths) == 0 {
		return "", fmt.Errorf("path: empty")
	}
	if len(paths) > 10 {
		return "", fmt.Errorf("paths: maximum is 10")
	}
	root, _, err := resolvePath(args.Root, args.Root, false)
	if err != nil {
		return "", err
	}
	offset := intArg(args.Offset, 1, 1, int(^uint(0)>>1))
	limit := intArg(args.Limit, 400, 1, 2000)
	var b strings.Builder
	for i, requested := range paths {
		if ctx.Err() != nil {
			appendUnread(&b, relativeRequests(args.Root, paths[i:]))
			break
		}
		abs, rel, resolveErr := resolvePath(args.Root, requested, false)
		if resolveErr != nil {
			if strings.Contains(resolveErr.Error(), "not found") {
				section := notFoundSection(ctx, root, relativeRequest(args.Root, requested))
				if !appendSection(&b, section, len(paths)-i-1) {
					appendUnread(&b, relativeRequests(args.Root, paths[i:]))
					break
				}
				continue
			}
			return "", resolveErr
		}
		section, sectionErr := readSection(abs, rel, offset, limit, responseLimit-b.Len()-512)
		if sectionErr != nil {
			return "", sectionErr
		}
		// A complete-file hash is recorded even when this response is only a line
		// window. If the file races with this best-effort capture, the next write
		// still compares the state that was actually captured.
		_ = recordRead(args.Reader, abs)
		if !appendSection(&b, section, len(paths)-i-1) {
			appendUnread(&b, relativeRequests(args.Root, paths[i:]))
			break
		}
	}
	return strings.TrimRight(b.String(), "\n"), nil
}

func readSection(abs, rel string, offset, limit, budget int) (string, error) {
	info, err := os.Stat(abs)
	if err != nil {
		return "", err
	}
	if info.IsDir() {
		return "", fmt.Errorf("path %q: is a directory", rel)
	}
	f, err := os.Open(abs)
	if err != nil {
		return "", err
	}
	defer f.Close()
	probe := make([]byte, 8192)
	n, _ := f.Read(probe)
	if bytes.IndexByte(probe[:n], 0) >= 0 {
		return fmt.Sprintf("%s · binary file (%d bytes), not shown", rel, info.Size()), nil
	}
	if _, err := f.Seek(0, 0); err != nil {
		return "", err
	}
	reader := bufio.NewReader(f)
	var lines []string
	total := 0
	for {
		line, readErr := reader.ReadString('\n')
		if len(line) > 0 {
			total++
			if total >= offset && total < offset+limit {
				line = strings.TrimSuffix(line, "\n")
				line = strings.TrimSuffix(line, "\r")
				lines = append(lines, line)
			}
		}
		if readErr != nil {
			if readErr != io.EOF {
				return "", readErr
			}
			break
		}
	}
	start := min(offset-1, total)
	end := min(start+len(lines), total)
	hasMore := end < total
	shownEnd := end
	var body strings.Builder
	for index, text := range lines {
		line := start + index
		row := fmt.Sprintf("%6d\t%s\n", line+1, truncateRunes(text, 2000))
		if body.Len()+len(row)+256 > budget {
			shownEnd = line
			hasMore = true
			break
		}
		body.WriteString(row)
	}
	var out strings.Builder
	displayStart := offset
	if total == 0 || offset > total {
		displayStart = 0
		shownEnd = 0
	}
	fmt.Fprintf(&out, "%s · lines %d-%d of %d · has_more: %s", rel, displayStart, shownEnd, total, boolText(hasMore))
	if hasMore {
		fmt.Fprintf(&out, " · next: offset=%d", shownEnd+1)
	}
	out.WriteByte('\n')
	out.WriteString(body.String())
	return strings.TrimRight(out.String(), "\n"), nil
}

func appendSection(b *strings.Builder, section string, remaining int) bool {
	extra := len(section)
	if b.Len() > 0 {
		extra += 2
	}
	if b.Len()+extra+256 > responseLimit {
		return false
	}
	if b.Len() > 0 {
		b.WriteString("\n\n")
	}
	b.WriteString(section)
	_ = remaining
	return true
}

func appendUnread(b *strings.Builder, paths []string) {
	if len(paths) == 0 {
		return
	}
	line := "\n\nnot read due to 64 KB response limit: " + strings.Join(paths, ", ")
	if b.Len()+len(line) <= responseLimit {
		b.WriteString(line)
	}
}

func notFoundSection(ctx context.Context, root, requested string) string {
	base := filepath.Base(requested)
	walked := walkFiles(ctx, root, root)
	var suggestions []string
	for _, file := range walked.files {
		if strings.EqualFold(filepath.Base(file.rel), base) {
			suggestions = append(suggestions, file.rel)
			if len(suggestions) == 3 {
				break
			}
		}
	}
	line := "not found: " + requested
	if len(suggestions) > 0 {
		line += "\nexisting files with the same basename: " + strings.Join(suggestions, ", ")
	}
	return line
}

func relativeRequests(root string, paths []string) []string {
	out := make([]string, 0, len(paths))
	for _, path := range paths {
		out = append(out, relativeRequest(root, path))
	}
	return out
}

func relativeRequest(root, path string) string {
	if rel, err := filepath.Rel(root, path); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return filepath.ToSlash(rel)
	}
	return path
}
