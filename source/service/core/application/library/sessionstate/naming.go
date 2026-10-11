package sessionstate

import (
	"strings"
	"unicode"
)

// A session's name and description are "automatic" while nobody chose them.
// There is no flag for it: the value itself tells. It is automatic when it is
//   - empty or one of the placeholders the clients and the server create a
//     session with ("New session", "Untitled", today's date as a label);
//   - what the keeper wrote last time (the previous state's title/summary);
//   - derived from the session's opening message (a prefix of it, which is
//     how a client names a session after what the person first wrote).
//
// Anything else was written by a person, or by the agent on purpose (a plan
// written into the ticket with naoki_update_ticket), and the keeper leaves it.

var namePlaceholders = map[string]bool{
	"":                 true,
	"new session":      true,
	"untitled":         true,
	"untitled session": true,
	"new chat":         true,
}

var descriptionPlaceholders = map[string]bool{
	"":                              true,
	"interactive workspace session": true,
}

// AutomaticName reports whether the ticket name is still one the session state
// keeper may overwrite.
func AutomaticName(current, previousTitle string, opening func() string) bool {
	n := normalize(current)
	if namePlaceholders[n] || dateLabel(n) {
		return true
	}
	if previousTitle != "" && n == normalize(previousTitle) {
		return true
	}
	return derivedFrom(n, opening())
}

// AutomaticDescription reports whether the ticket description is still one the
// session state keeper may overwrite.
func AutomaticDescription(current, previousSummary string, opening func() string) bool {
	n := normalize(current)
	if descriptionPlaceholders[n] {
		return true
	}
	if previousSummary != "" && n == normalize(previousSummary) {
		return true
	}
	return derivedFrom(n, opening())
}

// derivedFrom reports whether value is the opening message or its start (a
// name cut to fit, with or without an ellipsis).
func derivedFrom(value, opening string) bool {
	value = strings.TrimSpace(strings.TrimRight(value, ".…"))
	if value == "" {
		return false
	}
	return strings.HasPrefix(normalize(opening), value)
}

func normalize(s string) string {
	return strings.ToLower(strings.Join(strings.Fields(s), " "))
}

// monthWords are the words a date label may carry besides numbers: month
// names (English, Spanish; full and short) and the glue between them.
var monthWords = func() map[string]bool {
	out := map[string]bool{}
	for _, m := range []string{
		"january", "february", "march", "april", "may", "june", "july", "august", "september", "october", "november", "december",
		"jan", "feb", "mar", "apr", "jun", "jul", "aug", "sep", "sept", "oct", "nov", "dec",
		"enero", "febrero", "marzo", "abril", "mayo", "junio", "julio", "agosto", "septiembre", "setiembre", "octubre", "noviembre", "diciembre",
		"ene", "abr", "ago", "dic",
		"de", "of", "the",
	} {
		out[m] = true
	}
	return out
}()

// dateLabel reports whether a (normalized) name is only a date, the label a
// client gives a session before anyone names it: "October 7, 2026",
// "7 de octubre de 2026", "2026-10-07", "10/7/2026".
func dateLabel(name string) bool {
	words := strings.FieldsFunc(name, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	if len(words) < 2 || len(words) > 6 {
		return false
	}
	year := false
	for _, w := range words {
		switch {
		case allDigits(w) && len(w) == 4:
			year = true
		case allDigits(w) && len(w) <= 2:
		case monthWords[w]:
		default:
			return false
		}
	}
	return year
}

func allDigits(s string) bool {
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return s != ""
}
