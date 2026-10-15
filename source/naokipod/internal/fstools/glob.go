package fstools

import (
	"fmt"
	"regexp"
	"strings"
)

type globPattern struct {
	raw      string
	re       *regexp.Regexp
	basename bool
}

func compileGlob(raw string) ([]globPattern, error) {
	var out []globPattern
	for _, expanded := range expandBraces(strings.TrimSpace(filepathSlash(raw))) {
		if expanded == "" {
			continue
		}
		expr, err := globRegexp(expanded)
		if err != nil {
			return nil, fmt.Errorf("invalid glob %q: %w", raw, err)
		}
		re, err := regexp.Compile("^" + expr + "$")
		if err != nil {
			return nil, fmt.Errorf("invalid glob %q: %w", raw, err)
		}
		out = append(out, globPattern{raw: expanded, re: re, basename: !strings.Contains(expanded, "/")})
	}
	return out, nil
}

func expandBraces(s string) []string {
	open := strings.IndexByte(s, '{')
	if open < 0 {
		return []string{s}
	}
	closeRel := strings.IndexByte(s[open+1:], '}')
	if closeRel < 0 {
		return []string{s}
	}
	close := open + 1 + closeRel
	parts := strings.Split(s[open+1:close], ",")
	if len(parts) < 2 {
		return []string{s}
	}
	var out []string
	for _, part := range parts {
		out = append(out, expandBraces(s[:open]+part+s[close+1:])...)
	}
	return out
}

func globRegexp(pattern string) (string, error) {
	var b strings.Builder
	for i := 0; i < len(pattern); {
		switch pattern[i] {
		case '*':
			if i+1 < len(pattern) && pattern[i+1] == '*' {
				i += 2
				for i < len(pattern) && pattern[i] == '*' {
					i++
				}
				if i < len(pattern) && pattern[i] == '/' {
					b.WriteString("(?:.*/)?")
					i++
				} else {
					b.WriteString(".*")
				}
				continue
			}
			b.WriteString("[^/]*")
			i++
		case '?':
			b.WriteString("[^/]")
			i++
		case '[':
			end := strings.IndexByte(pattern[i+1:], ']')
			if end < 0 {
				return "", fmt.Errorf("unterminated character class")
			}
			end += i + 1
			class := pattern[i+1 : end]
			if class == "" {
				return "", fmt.Errorf("empty character class")
			}
			if class[0] == '!' {
				class = "^" + class[1:]
			}
			b.WriteByte('[')
			b.WriteString(class)
			b.WriteByte(']')
			i = end + 1
		default:
			b.WriteString(regexp.QuoteMeta(string(pattern[i])))
			i++
		}
	}
	return b.String(), nil
}

func matchGlobs(patterns []globPattern, rel string) bool {
	rel = filepathSlash(rel)
	base := rel
	if i := strings.LastIndexByte(rel, '/'); i >= 0 {
		base = rel[i+1:]
	}
	for _, pattern := range patterns {
		candidate := rel
		if pattern.basename {
			candidate = base
		}
		if pattern.re.MatchString(candidate) {
			return true
		}
	}
	return false
}

func filepathSlash(s string) string { return strings.ReplaceAll(s, "\\", "/") }

func splitGlobs(raw string) []string {
	var out []string
	for _, part := range strings.Split(raw, ",") {
		if part = strings.TrimSpace(part); part != "" {
			out = append(out, part)
		}
	}
	return out
}
