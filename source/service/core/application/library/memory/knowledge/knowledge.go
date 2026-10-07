// Package knowledge embeds Naoki's own notes (recipes, FAQ, rules) and parses
// them into platform notes. The files are the source of truth: the boot seeder
// copies them into mem_plt_memories, and a note leaves the table when its file
// leaves this directory.
package knowledge

import (
	"embed"
	"fmt"
	"io/fs"
	"sort"
	"strings"

	"naokiagents/service/core/domain/memory"
)

//go:embed platform/*.md
var platformFS embed.FS

// Platform parses every embedded platform seed. A malformed file is an error,
// which the unit tests turn into a failed build rather than a failed boot.
func Platform() ([]memory.PlatformNote, error) {
	return parseDir(platformFS, "platform")
}

func parseDir(fsys fs.FS, dir string) ([]memory.PlatformNote, error) {
	entries, err := fs.ReadDir(fsys, dir)
	if err != nil {
		return nil, fmt.Errorf("read seeds: %w", err)
	}
	var out []memory.PlatformNote
	seen := map[string]string{}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".md") {
			continue
		}
		path := dir + "/" + e.Name()
		raw, err := fs.ReadFile(fsys, path)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", path, err)
		}
		note, key, err := Parse(path, string(raw))
		if err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		if prev, dup := seen[key]; dup {
			return nil, fmt.Errorf("%s: key %q already used by %s", path, key, prev)
		}
		seen[key] = path
		out = append(out, note)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].SourceKey < out[j].SourceKey })
	return out, nil
}

var allowedFields = map[string]bool{
	"key": true, "scope": true, "kind": true, "nature": true, "audience": true,
	"tags": true, "evidence": true, "visibility": true, "public_summary": true,
}

// Parse reads one seed: YAML-ish frontmatter (flat "name: value" lines, lists
// as [a, b], "#" comments), then a body whose first H1 is the title. sourceKey
// is the file path; the returned key is the frontmatter's own identifier.
//
// A committed platform proposal (key starting with memory.ProposalKeyPrefix)
// keeps its key as the source key instead of the path, so the seeder's upsert
// turns the proposed row itself ACTIVE.
func Parse(sourceKey, raw string) (memory.PlatformNote, string, error) {
	front, rest, ok := splitFrontmatter(raw)
	if !ok {
		return memory.PlatformNote{}, "", fmt.Errorf("missing frontmatter")
	}
	fields := map[string]string{}
	for _, line := range strings.Split(front, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		name, value, found := strings.Cut(line, ":")
		if !found {
			return memory.PlatformNote{}, "", fmt.Errorf("frontmatter line %q is not name: value", line)
		}
		name = strings.TrimSpace(name)
		if !allowedFields[name] {
			return memory.PlatformNote{}, "", fmt.Errorf("unknown frontmatter field %q", name)
		}
		fields[name] = strings.TrimSpace(value)
	}
	if fields["key"] == "" {
		return memory.PlatformNote{}, "", fmt.Errorf("frontmatter key is required")
	}
	if fields["scope"] != "PLATFORM" {
		return memory.PlatformNote{}, "", fmt.Errorf("scope must be PLATFORM, got %q", fields["scope"])
	}

	title, body, ok := splitTitle(rest)
	if !ok {
		return memory.PlatformNote{}, "", fmt.Errorf("no H1 title")
	}

	if memory.IsProposalKey(fields["key"]) {
		sourceKey = fields["key"]
	}
	n := memory.PlatformNote{
		SourceKey:     sourceKey,
		Kind:          memory.PlatformKind(fields["kind"]),
		Visibility:    memory.VisibilityPrivate,
		PublicSummary: unquote(fields["public_summary"]),
		Audience:      parseList(fields["audience"]),
		Tags:          parseList(fields["tags"]),
		Title:         title,
		Body:          body,
		Status:        memory.PlatformActive,
	}
	switch strings.ToLower(fields["visibility"]) {
	case "", "private":
	case "public":
		n.Visibility = memory.VisibilityPublic
	default:
		return memory.PlatformNote{}, "", fmt.Errorf("unknown visibility %q", fields["visibility"])
	}
	if err := n.Validate(); err != nil {
		return memory.PlatformNote{}, "", err
	}
	n.ContentHash = n.ComputeHash()
	return n, fields["key"], nil
}

func splitFrontmatter(raw string) (front, rest string, ok bool) {
	raw = strings.ReplaceAll(raw, "\r\n", "\n")
	if !strings.HasPrefix(raw, "---\n") {
		return "", "", false
	}
	front, rest, ok = strings.Cut(raw[len("---\n"):], "\n---\n")
	return front, rest, ok
}

// splitTitle takes the first line that is an H1 as the title and everything
// after it as the body. Lines before it must be blank.
func splitTitle(rest string) (title, body string, ok bool) {
	lines := strings.Split(rest, "\n")
	for i, l := range lines {
		if strings.TrimSpace(l) == "" {
			continue
		}
		if !strings.HasPrefix(l, "# ") {
			return "", "", false
		}
		return strings.TrimSpace(l[2:]), strings.TrimSpace(strings.Join(lines[i+1:], "\n")), true
	}
	return "", "", false
}

func parseList(v string) []string {
	v = strings.TrimSpace(v)
	v = strings.TrimSuffix(strings.TrimPrefix(v, "["), "]")
	var out []string
	for _, p := range strings.Split(v, ",") {
		if p = unquote(strings.TrimSpace(p)); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func unquote(s string) string {
	if len(s) >= 2 && (s[0] == '"' && s[len(s)-1] == '"' || s[0] == '\'' && s[len(s)-1] == '\'') {
		return s[1 : len(s)-1]
	}
	return s
}
