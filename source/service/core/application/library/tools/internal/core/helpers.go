package core

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"
)

const MaxHumanLen = 120

func TruncateHuman(s string, max int) string {
	s = strings.TrimSpace(s)
	if max <= 0 {
		max = MaxHumanLen
	}
	if len(s) <= max {
		return s
	}
	const ell = "…"
	if max <= len(ell) {
		return ell[:max]
	}
	return s[:max-len(ell)] + ell
}

func PathBasename(path string) string {
	path = strings.TrimSpace(path)
	if path == "" {
		return ""
	}
	base := filepath.Base(path)
	if base == "." || base == "/" {
		return TruncateHuman(path, MaxHumanLen)
	}
	return TruncateHuman(base, MaxHumanLen)
}

// TOONString returns s as a TOON scalar suitable for a comma-delimited row.
// Ordinary paths and names stay compact; values whose syntax could be
// ambiguous are quoted using Go's JSON-compatible string quoting.
func TOONString(s string) string {
	if s == "" || s == "true" || s == "false" || s == "null" || s == "-" || s == "#" ||
		strings.TrimSpace(s) != s || strings.HasPrefix(s, "-") || strings.HasPrefix(s, "#") || toonNumericLike(s) {
		return strconv.Quote(s)
	}
	for _, r := range s {
		switch r {
		case ',', ':', '"', '\\', '[', ']', '{', '}':
			return strconv.Quote(s)
		}
		if r < 0x20 {
			return strconv.Quote(s)
		}
	}
	return s
}

func toonNumericLike(s string) bool {
	if s == "" {
		return false
	}
	i := 0
	if s[0] == '+' || s[0] == '-' {
		i++
	}
	start := i
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
	}
	if i == start {
		return false
	}
	if i < len(s) && s[i] == '.' {
		i++
		fractionStart := i
		for i < len(s) && s[i] >= '0' && s[i] <= '9' {
			i++
		}
		if i == fractionStart {
			return false
		}
	}
	if i < len(s) && (s[i] == 'e' || s[i] == 'E') {
		i++
		if i < len(s) && (s[i] == '+' || s[i] == '-') {
			i++
		}
		exponentStart := i
		for i < len(s) && s[i] >= '0' && s[i] <= '9' {
			i++
		}
		if i == exponentStart {
			return false
		}
	}
	return i == len(s)
}

func DecodeArgs(raw json.RawMessage, v any) error {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return fmt.Errorf("invalid arguments: %v", err)
	}
	valid := jsonFieldNames(reflect.TypeOf(v))
	valid["workspace"] = struct{}{}
	for field := range fields {
		if _, ok := valid[field]; ok {
			continue
		}
		names := make([]string, 0, len(valid))
		for name := range valid {
			names = append(names, name)
		}
		sort.Strings(names)
		suggestion := closestArgument(field, names)
		if suggestion != "" {
			return fmt.Errorf("unknown argument %q; did you mean %q? valid: %s", field, suggestion, strings.Join(names, ", "))
		}
		return fmt.Errorf("unknown argument %q; valid: %s", field, strings.Join(names, ", "))
	}
	if err := json.Unmarshal(raw, v); err != nil {
		return fmt.Errorf("invalid arguments: %v", err)
	}
	return nil
}

// DecodeArgsLoose decodes only the fields v names and ignores the rest. Use it
// for display helpers that read a subset of a tool's arguments; tool execution
// uses DecodeArgs, which rejects unknown arguments.
func DecodeArgsLoose(raw json.RawMessage, v any) error {
	if err := json.Unmarshal(raw, v); err != nil {
		return fmt.Errorf("invalid arguments: %v", err)
	}
	return nil
}

func jsonFieldNames(t reflect.Type) map[string]struct{} {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	out := map[string]struct{}{}
	if t.Kind() != reflect.Struct {
		return out
	}
	for i := 0; i < t.NumField(); i++ {
		field := t.Field(i)
		if field.Anonymous {
			for name := range jsonFieldNames(field.Type) {
				out[name] = struct{}{}
			}
		}
		name := strings.Split(field.Tag.Get("json"), ",")[0]
		if name == "-" {
			continue
		}
		if name == "" {
			name = field.Name
		}
		out[name] = struct{}{}
	}
	return out
}

func closestArgument(unknown string, valid []string) string {
	for _, name := range valid {
		if name == "path" && (unknown == "search_root" || unknown == "root_path") {
			return name
		}
	}
	// Only suggest a name that is plausibly a typo; a far-off guess misleads.
	best, distance := "", 3
	for _, name := range valid {
		if d := editDistance(unknown, name); d <= distance {
			best, distance = name, d
		}
	}
	return best
}

func editDistance(a, b string) int {
	ar, br := []rune(a), []rune(b)
	previous := make([]int, len(br)+1)
	for i := range previous {
		previous[i] = i
	}
	for i, ca := range ar {
		current := make([]int, len(br)+1)
		current[0] = i + 1
		for j, cb := range br {
			cost := 0
			if ca != cb {
				cost = 1
			}
			current[j+1] = min(current[j]+1, previous[j+1]+1, previous[j]+cost)
		}
		previous = current
	}
	return previous[len(br)]
}

func Feedback(format string, args ...any) (Result, error) {
	return Result{Content: fmt.Sprintf(format, args...)}, nil
}
