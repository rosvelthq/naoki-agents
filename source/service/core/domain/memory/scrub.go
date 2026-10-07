package memory

import (
	"regexp"
	"strings"
)

// Redacted replaces every secret the scrubber finds.
const Redacted = "[REDACTED]"

// minKnownSecretLen keeps a short or empty configured value (a bare "1", a
// blank env var) from masking ordinary words all over a note.
const minKnownSecretLen = 6

var (
	reBearer      = regexp.MustCompile(`(?i)\b(bearer)\s+[A-Za-z0-9._~+/=-]{8,}`)
	reBearerHead  = regexp.MustCompile(`(?i)^bearer\s+`)
	reGitHub      = regexp.MustCompile(`\bgh[pousr]_[A-Za-z0-9]{20,}\b`)
	reAWSKey      = regexp.MustCompile(`\b(?:AKIA|ASIA)[0-9A-Z]{16}\b`)
	reJWT         = regexp.MustCompile(`\beyJ[A-Za-z0-9_-]{5,}\.[A-Za-z0-9_-]{5,}\.[A-Za-z0-9_-]*`)
	rePrivateKey  = regexp.MustCompile(`(?s)-{5}BEGIN [A-Z ]*PRIVATE KEY-{5}.*?(?:-{5}END [A-Z ]*PRIVATE KEY-{5}|$)`)
	reConnString  = regexp.MustCompile(`([A-Za-z][A-Za-z0-9+.-]*://[^\s:/@]+:)([^\s@/]+)(@)`)
	reSecretPairs = regexp.MustCompile(`(?i)\b((?:[a-z0-9_-]*(?:password|passwd|secret|token|api[_-]?key))\s*[=:]\s*)("[^"]*"|'[^']*'|[^\s"',;]+)`)
)

// Scrub masks secrets in text and reports whether it found any. known are
// values the caller knows are secret (project variables, tokens in play);
// the patterns catch the common shapes of the rest.
//
// Masking is best effort: callers must reject a note when a second Scrub of
// the result still reports something. The mask itself never counts as one.
func Scrub(text string, known ...string) (clean string, found bool) {
	clean = text
	mark := func(changed bool) {
		if changed {
			found = true
		}
	}

	for _, k := range known {
		if len(strings.TrimSpace(k)) < minKnownSecretLen {
			continue
		}
		if strings.Contains(clean, k) {
			clean = strings.ReplaceAll(clean, k, Redacted)
			found = true
		}
	}

	for _, re := range []*regexp.Regexp{rePrivateKey, reJWT, reGitHub, reAWSKey} {
		next := re.ReplaceAllString(clean, Redacted)
		mark(next != clean)
		clean = next
	}

	// A token has a digit in it; "bearer authentication" is prose.
	next := reBearer.ReplaceAllStringFunc(clean, func(m string) string {
		if !strings.ContainsAny(m, "0123456789") {
			return m
		}
		return reBearerHead.FindString(m) + Redacted
	})
	mark(next != clean)
	clean = next

	next = reConnString.ReplaceAllStringFunc(clean, func(m string) string {
		parts := reConnString.FindStringSubmatch(m)
		if parts[2] == Redacted {
			return m
		}
		return parts[1] + Redacted + parts[3]
	})
	mark(next != clean)
	clean = next

	next = reSecretPairs.ReplaceAllStringFunc(clean, func(m string) string {
		parts := reSecretPairs.FindStringSubmatch(m)
		if strings.Trim(parts[2], `"'`) == Redacted {
			return m
		}
		return parts[1] + Redacted
	})
	mark(next != clean)
	clean = next

	return clean, found
}

// Sensitive reports whether text still carries something Scrub would mask.
func Sensitive(text string) bool {
	_, found := Scrub(text)
	return found
}
