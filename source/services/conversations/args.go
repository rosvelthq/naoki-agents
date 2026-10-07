package conversations

import (
	"bytes"
	"encoding/json"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	// MaxArgsViewBytes caps CallView.Args.
	MaxArgsViewBytes = 4000
	// MaxResultPreviewRunes caps ToolResultView.Preview for chat rows.
	MaxResultPreviewRunes = 4000

	redactedValue = "[redacted]"
)

// ArgsView returns the call arguments as JSON for the view: values under
// secret-looking keys are replaced by "[redacted]" and the result is capped at
// MaxArgsViewBytes. When the redacted JSON does not fit, the field becomes a
// JSON string holding a prefix of it, so it is always valid JSON. Empty or
// invalid input yields nil.
func ArgsView(arguments json.RawMessage) json.RawMessage {
	trimmed := bytes.TrimSpace(arguments)
	if len(trimmed) == 0 || string(trimmed) == "null" {
		return nil
	}
	var value any
	dec := json.NewDecoder(bytes.NewReader(trimmed))
	dec.UseNumber()
	if err := dec.Decode(&value); err != nil {
		return nil
	}
	redacted, err := json.Marshal(redactValue(value))
	if err != nil {
		return nil
	}
	if len(redacted) <= MaxArgsViewBytes {
		return redacted
	}
	// Leave room for the JSON string quotes and the ellipsis; escaping can
	// grow the text, so shrink until the encoded string fits.
	text := string(redacted)
	for limit := MaxArgsViewBytes - 8; limit > 0; limit /= 2 {
		cut := text[:limit]
		for !utf8.ValidString(cut) && len(cut) > 0 {
			cut = cut[:len(cut)-1]
		}
		encoded, err := json.Marshal(cut + "…")
		if err == nil && len(encoded) <= MaxArgsViewBytes {
			return encoded
		}
	}
	return nil
}

func redactValue(value any) any {
	switch v := value.(type) {
	case map[string]any:
		for key, item := range v {
			if IsSecretKey(key) {
				v[key] = redactedValue
				continue
			}
			v[key] = redactValue(item)
		}
		return v
	case []any:
		for i, item := range v {
			v[i] = redactValue(item)
		}
		return v
	default:
		return value
	}
}

var secretWords = map[string]bool{
	"token": true, "secret": true, "password": true, "passwd": true,
	"apikey": true, "authorization": true, "cookie": true,
	"credential": true, "credentials": true, "private": true,
}

// IsSecretKey reports whether a JSON key names a secret. The key is split into
// words (separators and camelCase); a word matches when it is a secret word,
// when "api" is followed by "key", or when "key" is the whole key or its last
// word. Counters such as max_tokens or tokens_used do not match.
func IsSecretKey(key string) bool {
	words := keyWords(key)
	for i, w := range words {
		if secretWords[w] {
			return true
		}
		if w == "key" && (i == len(words)-1 || (i > 0 && words[i-1] == "api")) {
			return true
		}
	}
	return false
}

func keyWords(key string) []string {
	var words []string
	var cur []rune
	flush := func() {
		if len(cur) > 0 {
			words = append(words, strings.ToLower(string(cur)))
			cur = cur[:0]
		}
	}
	runes := []rune(key)
	for i, r := range runes {
		switch {
		case !unicode.IsLetter(r) && !unicode.IsDigit(r):
			flush()
		case unicode.IsUpper(r) && len(cur) > 0 &&
			(unicode.IsLower(runes[i-1]) || (i+1 < len(runes) && unicode.IsLower(runes[i+1]))):
			flush()
			cur = append(cur, r)
		default:
			cur = append(cur, r)
		}
	}
	flush()
	return words
}

// TruncateRunes cuts value to at most limit runes.
func TruncateRunes(value string, limit int) string {
	runes := []rune(value)
	if len(runes) <= limit {
		return value
	}
	return string(runes[:limit])
}

// ToolOutputPreview is what a tool result streams to the UI: at most
// MaxResultPreviewRunes, ending in "…" when cut. Live frames and reloaded
// history then show the same bytes, and a 1000-line file read never travels whole.
func ToolOutputPreview(value string) string {
	if len([]rune(value)) <= MaxResultPreviewRunes {
		return value
	}
	return TruncateRunes(value, MaxResultPreviewRunes) + "…"
}
