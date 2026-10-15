package fstools

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"
)

func toonString(s string) string {
	_, numeric := strconv.ParseFloat(s, 64)
	if s != "" && strings.TrimSpace(s) == s && !strings.ContainsAny(s, ",:\"\\[]{}\n\r\t") && s != "true" && s != "false" && s != "null" && s != "-" && s != "#" && !strings.HasPrefix(s, "-") && !strings.HasPrefix(s, "#") && numeric != nil {
		return s
	}
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch r {
		case '\\':
			b.WriteString(`\\`)
		case '"':
			b.WriteString(`\"`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		default:
			if unicode.IsPrint(r) {
				b.WriteRune(r)
			} else {
				fmt.Fprintf(&b, `\u%04x`, r)
			}
		}
	}
	b.WriteByte('"')
	return b.String()
}

func truncateRunes(s string, max int) string {
	runes := []rune(s)
	if len(runes) <= max {
		return s
	}
	return string(runes[:max]) + fmt.Sprintf("…(+%d chars)", len(runes)-max)
}

func boolText(v bool) string {
	if v {
		return "true"
	}
	return "false"
}

func countLines(s string) int {
	if s == "" {
		return 0
	}
	n := strings.Count(s, "\n")
	if !strings.HasSuffix(s, "\n") {
		n++
	}
	return n
}
