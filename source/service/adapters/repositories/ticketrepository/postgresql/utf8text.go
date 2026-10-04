package postgresql

import (
	"strings"
	"unicode/utf8"
)

// utf8Text replaces invalid UTF-8 byte sequences and NUL so Postgres TEXT
// inserts do not fail with SQLSTATE 22021 (invalid_byte_sequence). NUL is
// valid UTF-8 but Postgres rejects it in text all the same.
func utf8Text(s string) string {
	if s == "" || (utf8.ValidString(s) && !strings.ContainsRune(s, 0)) {
		return s
	}
	return strings.ReplaceAll(strings.ToValidUTF8(s, "�"), "\x00", "�")
}
