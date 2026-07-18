package main

import (
	"os"
	"regexp"
	"sort"
	"strings"
)

const (
	ansiReset     = "\033[0m"
	ansiBold      = "\033[1m"
	ansiBoldCyan  = "\033[1;36m"
	ansiBoldGreen = "\033[1;32m"
	ansiDim       = "\033[2m"
	ansiGreen     = "\033[32m"
	ansiYellow    = "\033[33m"
	ansiCyan      = "\033[36m"
	ansiRed       = "\033[31m"
)

// highlightTerms are replaced longest-first so ".env.example" wins over ".env".
var highlightTerms = []string{
	"EXTERNALS__GITHUB__PRIVATE_KEY_PATH",
	"EXTERNALS__GITHUB__PRIVATE_KEY",
	"DOCKER_HOST",
	".env.example",
	".env",
	"docker-compose",
	"docker compose",
	"insecure-registries",
	"insecure-registry",
	"API_URL",
	"DB_URL",
	"SERVICE_ROLE_KEY",
	"PUBLISHABLE_KEY",
	"ANON_KEY",
	"supabase",
}

var (
	reBackticks  = regexp.MustCompile("`[^`]+`")
	reQuoted     = regexp.MustCompile(`"[^"]+"`)
	reParensPath = regexp.MustCompile(`\([^)]+\)`)
	reAbsPath    = regexp.MustCompile(`/[\w./~-]+`)
	reRelPath    = regexp.MustCompile(`source/[\w./~-]+`)
)

func colorEnabled() bool {
	if v := os.Getenv("NO_COLOR"); v != "" {
		return false
	}
	if v := os.Getenv("FORCE_COLOR"); v != "" && v != "0" {
		return true
	}
	return termIsTerminal(os.Stderr)
}

func paint(code, s string) string {
	if !colorEnabled() {
		return s
	}
	return code + s + ansiReset
}

func highlightMsg(msg string) string {
	return highlightWith(msg, ansiYellow, ansiCyan)
}

func highlightErr(msg string) string {
	return highlightWith(msg, ansiRed, ansiRed)
}

func highlightWith(msg, termColor, pathColor string) string {
	if !colorEnabled() {
		return msg
	}
	msg = highlightPattern(msg, reQuoted, pathColor)
	msg = highlightPattern(msg, reAbsPath, pathColor)
	msg = highlightPattern(msg, reRelPath, pathColor)
	msg = highlightParensPaths(msg, pathColor)
	msg = highlightPattern(msg, reBackticks, termColor)
	msg = highlightTermsIn(msg, highlightTerms, termColor)
	return msg
}

func highlightParensPaths(s, color string) string {
	return reParensPath.ReplaceAllStringFunc(s, func(m string) string {
		if strings.Contains(m, "/") {
			return paint(color, m)
		}
		return m
	})
}

func highlightPattern(s string, re *regexp.Regexp, color string) string {
	return re.ReplaceAllStringFunc(s, func(m string) string {
		return paint(color, m)
	})
}

func highlightTermsIn(s string, terms []string, color string) string {
	sorted := append([]string(nil), terms...)
	sort.Slice(sorted, func(i, j int) bool { return len(sorted[i]) > len(sorted[j]) })
	for _, term := range sorted {
		s = replaceUnpainted(s, term, paint(color, term))
	}
	return s
}

func replaceUnpainted(s, old, repl string) string {
	if old == "" {
		return s
	}
	var b strings.Builder
	painted := false
	for i := 0; i < len(s); {
		if strings.HasPrefix(s[i:], ansiReset) {
			b.WriteString(ansiReset)
			painted = false
			i += len(ansiReset)
			continue
		}
		if strings.HasPrefix(s[i:], "\033[") {
			j := i + 2
			for j < len(s) && s[j] != 'm' {
				j++
			}
			if j < len(s) {
				j++
			}
			b.WriteString(s[i:j])
			painted = true
			i = j
			continue
		}
		if !painted && strings.HasPrefix(s[i:], old) {
			b.WriteString(repl)
			i += len(old)
			continue
		}
		b.WriteByte(s[i])
		i++
	}
	return b.String()
}
