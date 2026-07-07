package library

import (
	"regexp"
	"strings"

	evalappend "naokiagents/service/core/application/library/ticketeventappend/evaluated"
)

var (
	pathLikeRE      = regexp.MustCompile(`(?i)(?:^|[\s"'(])([\w./-]+\.(?:go|sql|md|yaml|yml|json|tsx?|jsx?|toml|mod|sum|env|html|css|proto|rs|py|sh))(?:$|[\s"'),:;])`)
	migrationHintRE = regexp.MustCompile(`(?i)(migration|supabase/migrations|schema change)`)
)

// CandidatePaths extracts likely file paths from ticket text and evaluation payload.
//
// Deprecated: regex over description/eval only; fixed extension allowlist and
// supabase/migrations hint — not stack-agnostic. IP-438.
func CandidatePaths(description string, evaluatedPayload []byte, extraTexts ...string) []string {
	var corpus strings.Builder
	corpus.WriteString(description)
	corpus.WriteByte('\n')
	for _, t := range extraTexts {
		corpus.WriteString(t)
		corpus.WriteByte('\n')
	}
	if msg := evalappend.TechnicalMessage(evaluatedPayload); msg != "" {
		corpus.WriteString(msg)
		corpus.WriteByte('\n')
	}
	text := corpus.String()
	seen := map[string]struct{}{}
	var out []string
	for _, m := range pathLikeRE.FindAllStringSubmatch(text, -1) {
		p := normalizePath(m[1])
		if p == "" {
			continue
		}
		if _, ok := seen[p]; ok {
			continue
		}
		seen[p] = struct{}{}
		out = append(out, p)
	}
	if migrationHintRE.MatchString(text) {
		for _, p := range []string{"supabase/migrations/"} {
			if _, ok := seen[p]; !ok {
				seen[p] = struct{}{}
				out = append(out, p)
			}
		}
	}
	return out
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
