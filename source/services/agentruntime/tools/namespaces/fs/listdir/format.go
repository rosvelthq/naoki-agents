package listdir

import (
	"fmt"
	"strings"
	"unicode"
)

type chunkMeta struct {
	Offset     int
	Limit      int
	HasMore    bool
	ChildLimit int
	ItemsCount int // visible immediate children of base path (post-filter)
}

type fieldSet struct {
	kind       bool
	childCount bool
}

type omittedFieldSet struct {
	reason bool
}

type listedEntry struct {
	path       string
	kind       string
	childCount int
}

func encodeTOON(listed []listedEntry, omitted []omittedEntry, truncated bool, chunk chunkMeta, lf fieldSet, of omittedFieldSet) string {
	var b strings.Builder
	listedCols := listedColumns(lf)
	fmt.Fprintf(&b, "listed[%d,]{%s}:\n", len(listed), strings.Join(listedCols, ","))
	for _, e := range listed {
		b.WriteString("  ")
		b.WriteString(toonString(e.path, ','))
		if lf.kind {
			b.WriteByte(',')
			b.WriteString(toonString(e.kind, ','))
		}
		if lf.childCount {
			b.WriteByte(',')
			fmt.Fprintf(&b, "%d", e.childCount)
		}
		b.WriteByte('\n')
	}
	if len(omitted) > 0 {
		omittedCols := omittedColumns(of)
		fmt.Fprintf(&b, "omitted[%d,]{%s}:\n", len(omitted), strings.Join(omittedCols, ","))
		for _, o := range omitted {
			b.WriteString("  ")
			b.WriteString(toonString(o.path, ','))
			if of.reason {
				b.WriteByte(',')
				b.WriteString(toonString(o.reason, ','))
			}
			b.WriteByte('\n')
		}
	}
	fmt.Fprintf(&b, "chunk{offset,limit,has_more,child_limit}:\n  %d,%d,%s,%d\n",
		chunk.Offset, chunk.Limit, boolTOON(chunk.HasMore), chunk.ChildLimit)
	fmt.Fprintf(&b, "items_count: %d\n", chunk.ItemsCount)
	if truncated {
		b.WriteString("truncated: true\n")
	}
	return strings.TrimRight(b.String(), "\n")
}

func listedColumns(f fieldSet) []string {
	cols := []string{"path"}
	if f.kind {
		cols = append(cols, "kind")
	}
	if f.childCount {
		cols = append(cols, "child_count")
	}
	return cols
}

func omittedColumns(f omittedFieldSet) []string {
	cols := []string{"path"}
	if f.reason {
		cols = append(cols, "reason")
	}
	return cols
}

func boolTOON(v bool) string {
	if v {
		return "true"
	}
	return "false"
}

func toonString(s string, delim rune) string {
	if needsTOONQuotes(s, delim) {
		return `"` + escapeTOON(s) + `"`
	}
	return s
}

func needsTOONQuotes(s string, delim rune) bool {
	if s == "" || s == "true" || s == "false" || s == "null" || s == "-" || s == "#" {
		return true
	}
	if strings.HasPrefix(s, "-") || strings.HasPrefix(s, "#") {
		return true
	}
	if strings.TrimSpace(s) != s {
		return true
	}
	if isTOONNumericLike(s) {
		return true
	}
	for _, r := range s {
		switch r {
		case delim, ':', '"', '\\', '[', ']', '{', '}':
			return true
		}
		if r < 0x20 {
			return true
		}
	}
	return false
}

func isTOONNumericLike(s string) bool {
	if s == "" {
		return false
	}
	i := 0
	if s[0] == '+' || s[0] == '-' {
		i = 1
		if i >= len(s) {
			return false
		}
	}
	digits := false
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		digits = true
		i++
	}
	if !digits {
		return false
	}
	if i < len(s) && s[i] == '.' {
		i++
		frac := false
		for i < len(s) && s[i] >= '0' && s[i] <= '9' {
			frac = true
			i++
		}
		if !frac {
			return false
		}
	}
	if i < len(s) && (s[i] == 'e' || s[i] == 'E') {
		i++
		if i < len(s) && (s[i] == '+' || s[i] == '-') {
			i++
		}
		exp := false
		for i < len(s) && s[i] >= '0' && s[i] <= '9' {
			exp = true
			i++
		}
		if !exp {
			return false
		}
	}
	return i == len(s)
}

func escapeTOON(s string) string {
	var b strings.Builder
	b.Grow(len(s) + 8)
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
			if r < 0x20 {
				fmt.Fprintf(&b, `\u%04x`, r)
				continue
			}
			if unicode.IsPrint(r) || r >= 0x80 {
				b.WriteRune(r)
				continue
			}
			fmt.Fprintf(&b, `\u%04x`, r)
		}
	}
	return b.String()
}
