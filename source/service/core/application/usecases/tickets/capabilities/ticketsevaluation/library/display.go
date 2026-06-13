package library

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"unicode"
)

const maxDisplayChars = 6000

var pathLikeRE = regexp.MustCompile(`(?i)(?:^|[\s"'(])([\w./-]+\.(?:go|sql|md|yaml|yml|json|tsx?|jsx?|toml|mod|sum|env|html|css|proto|rs|py|sh))(?:$|[\s"'),:;])`)

// FormatDisplayMessage renders the user-facing evaluation summary (LLM plan text only).
// Verdict, complexity, and confidence live in structured payload fields — not here.
func FormatDisplayMessage(summary string) string {
	return strings.TrimSpace(truncate(summary, maxDisplayChars))
}

// FormatTechnicalMessage renders the implementation preview for downstream jobs.
// Structured verdict/complexity/confidence are omitted; they are stored as JSON fields.
func FormatTechnicalMessage(summary, reasoning string, repoKeys []string) string {
	var b strings.Builder
	if keys := sortedRepoKeys(repoKeys); len(keys) > 0 {
		fmt.Fprintf(&b, "repos=%s\n", strings.Join(keys, ", "))
	}
	if s := strings.TrimSpace(summary); s != "" {
		if b.Len() > 0 {
			b.WriteByte('\n')
		}
		b.WriteString("plan:\n")
		b.WriteString(truncate(s, maxDisplayChars))
		b.WriteByte('\n')
	}
	if r := strings.TrimSpace(reasoning); r != "" {
		b.WriteString("\nanalysis:\n")
		b.WriteString(truncate(r, maxDisplayChars))
		b.WriteByte('\n')
	}
	if paths := LikelyFilePaths(summary, reasoning); len(paths) > 0 {
		b.WriteString("\nfiles:\n")
		for _, p := range paths {
			fmt.Fprintf(&b, "- %s\n", p)
		}
	}
	return strings.TrimSpace(b.String())
}

// LikelyFilePaths extracts probable file paths mentioned in evaluation text.
func LikelyFilePaths(texts ...string) []string {
	seen := map[string]struct{}{}
	var out []string
	for _, text := range texts {
		for _, m := range pathLikeRE.FindAllStringSubmatch(text, -1) {
			p := normalizePath(m[1])
			if p == "" || !isLikelyFilePath(p) {
				continue
			}
			if _, ok := seen[p]; ok {
				continue
			}
			seen[p] = struct{}{}
			out = append(out, p)
		}
	}
	sort.Strings(out)
	return out
}

func isLikelyFilePath(p string) bool {
	if strings.Contains(p, "/") {
		return true
	}
	if strings.ContainsFunc(p, unicode.IsUpper) {
		return false
	}
	switch p {
	case "globals.css", "package.json", "go.mod", "go.sum", "page.tsx", "layout.tsx":
		return true
	default:
		return strings.Count(p, ".") == 1
	}
}

func sortedRepoKeys(repoKeys []string) []string {
	if len(repoKeys) == 0 {
		return nil
	}
	keys := append([]string(nil), repoKeys...)
	sort.Strings(keys)
	return keys
}

func normalizePath(p string) string {
	p = strings.Trim(p, `"'`)
	p = strings.TrimPrefix(p, "./")
	p = strings.TrimSpace(p)
	if p == "" || strings.Contains(p, "..") {
		return ""
	}
	return p
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}
