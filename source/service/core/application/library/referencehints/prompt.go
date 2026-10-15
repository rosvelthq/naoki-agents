package referencehints

import (
	"fmt"
	"strings"
)

func Prompt(resolutions []Resolution) string {
	if len(resolutions) == 0 {
		return ""
	}
	var out strings.Builder
	out.WriteString("## Selected element")
	for i, resolution := range resolutions {
		if i > 0 {
			out.WriteString("\n")
		}
		label := trimPromptValue(resolution.Ref.Label, 80)
		if label == "" {
			label = "element"
		}
		route := trimPromptValue(resolution.Ref.Route, 120)
		if route == "" {
			route = "the current route"
		}
		fmt.Fprintf(&out, "\nThe user selected %s on %s. Search results for it (verify before editing):\n", label, route)
		if len(resolution.Candidates) == 0 {
			out.WriteString("no exact text match; the text may be generated or transformed\n")
			continue
		}
		for _, candidate := range resolution.Candidates {
			fmt.Fprintf(&out, "- %s:%d — %s match: %q\n", candidate.Path, candidate.Line, candidate.Query.Kind, candidate.Snippet)
		}
	}
	return strings.TrimRight(out.String(), "\n")
}

func trimPromptValue(value string, max int) string {
	value = collapse(value)
	runes := []rune(value)
	if len(runes) <= max {
		return value
	}
	return string(runes[:max-1]) + "…"
}
