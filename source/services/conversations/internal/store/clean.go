package store

import (
	"bytes"
	"encoding/json"
	"strings"
	"unicode/utf8"
)

// Postgres refuses two things that tool output routinely contains: invalid
// UTF-8 (SQLSTATE 22021 on text, the bug PR #320 patched for the old table)
// and NUL — "\u0000" is rejected inside jsonb even when escaped. Both are
// replaced by U+FFFD at the storage boundary, so no writer has to remember.

// CleanText makes s storable in a text column.
func CleanText(s string) string {
	if utf8.ValidString(s) && !strings.ContainsRune(s, 0) {
		return s
	}
	return strings.ReplaceAll(strings.ToValidUTF8(s, "�"), "\x00", "�")
}

// CleanJSON makes raw storable in a jsonb column. It rewrites string values
// and object keys only; numbers keep their exact text (UseNumber) and an
// already-escaped backslash sequence such as `\\u0000` is left alone, because
// it decodes to the six characters `\u0000`, not to NUL.
func CleanJSON(raw []byte) ([]byte, error) {
	if utf8.Valid(raw) && !bytes.Contains(raw, []byte(`\u0000`)) {
		return raw, nil
	}
	dec := json.NewDecoder(bytes.NewReader(bytes.ToValidUTF8(raw, []byte("�"))))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(cleanValue(v)); err != nil {
		return nil, err
	}
	return bytes.TrimRight(buf.Bytes(), "\n"), nil
}

func cleanValue(v any) any {
	switch t := v.(type) {
	case string:
		return CleanText(t)
	case []any:
		for i := range t {
			t[i] = cleanValue(t[i])
		}
		return t
	case map[string]any:
		out := make(map[string]any, len(t))
		for k, val := range t {
			out[CleanText(k)] = cleanValue(val)
		}
		return out
	default:
		return v
	}
}
