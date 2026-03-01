package parse

import (
	"regexp"
	"strings"
)

// ExtractJSON returns the first JSON payload from a raw string, stripping an
// optional markdown code block (```json ... ``` or ``` ... ```). Use this
// before unmarshaling when the input is a model response that may wrap JSON
// in code blocks.
func ExtractJSON(raw string) string {
	raw = strings.TrimSpace(raw)
	re := regexp.MustCompile(`(?s)` + "`" + "`" + "`" + `(?:json)?\s*([^` + "`" + `]+)` + "`" + "`" + "`")
	if m := re.FindStringSubmatch(raw); len(m) > 1 {
		return strings.TrimSpace(m[1])
	}
	return raw
}
