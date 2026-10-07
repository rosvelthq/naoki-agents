package conversations

import (
	"encoding/json"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestIsSecretKey(t *testing.T) {
	t.Parallel()
	secret := []string{"token", "access_token", "accessToken", "GITHUB_TOKEN", "secret", "client_secret", "password", "passwd",
		"api_key", "apiKey", "apikey", "X-Api-Key", "key", "access_key", "secretAccessKey", "Authorization", "cookie",
		"Set-Cookie", "credentials", "private_key", "private"}
	for _, k := range secret {
		if !IsSecretKey(k) {
			t.Errorf("%q should be secret", k)
		}
	}
	plain := []string{"max_tokens", "tokens_used", "maxTokens", "path", "command", "keyword", "keys", "key_name", "monkey", "url", "limit"}
	for _, k := range plain {
		if IsSecretKey(k) {
			t.Errorf("%q should not be secret", k)
		}
	}
}

func TestArgsViewRedactsNested(t *testing.T) {
	t.Parallel()
	in := json.RawMessage(`{"url":"https://x","max_tokens":10,"headers":{"Authorization":"Bearer abc","Accept":"a"},"items":[{"api_key":"k","n":1}],"password":{"a":1}}`)
	out := ArgsView(in)
	var got map[string]any
	if err := json.Unmarshal(out, &got); err != nil {
		t.Fatalf("invalid json %s: %v", out, err)
	}
	if strings.Contains(string(out), "abc") || strings.Contains(string(out), `"k"`) {
		t.Fatalf("secret leaked: %s", out)
	}
	headers := got["headers"].(map[string]any)
	if headers["Authorization"] != "[redacted]" || headers["Accept"] != "a" {
		t.Fatalf("headers = %v", headers)
	}
	if got["max_tokens"].(float64) != 10 || got["url"] != "https://x" || got["password"] != "[redacted]" {
		t.Fatalf("got = %v", got)
	}
	if got["items"].([]any)[0].(map[string]any)["api_key"] != "[redacted]" {
		t.Fatalf("items = %v", got["items"])
	}
}

func TestArgsViewCapAndEdges(t *testing.T) {
	t.Parallel()
	if ArgsView(nil) != nil || ArgsView(json.RawMessage(`null`)) != nil || ArgsView(json.RawMessage(`{bad`)) != nil {
		t.Fatal("empty/invalid should be nil")
	}
	big, _ := json.Marshal(map[string]string{"content": strings.Repeat("é\"", 5000)})
	out := ArgsView(big)
	if len(out) == 0 || len(out) > MaxArgsViewBytes || !json.Valid(out) || !utf8.Valid(out) {
		t.Fatalf("len=%d valid=%v", len(out), json.Valid(out))
	}
	small := ArgsView(json.RawMessage(`{"a":1}`))
	if string(small) != `{"a":1}` {
		t.Fatalf("small = %s", small)
	}
}

func TestTruncateRunes(t *testing.T) {
	t.Parallel()
	if got := TruncateRunes(strings.Repeat("é", 4001), MaxResultPreviewRunes); len([]rune(got)) != 4000 {
		t.Fatalf("runes = %d", len([]rune(got)))
	}
	if TruncateRunes("abc", 4000) != "abc" {
		t.Fatal("short string changed")
	}
}

func TestToolOutputPreview_CapsLongOutput(t *testing.T) {
	short := "ok"
	if got := ToolOutputPreview(short); got != short {
		t.Fatalf("short output changed: %q", got)
	}
	long := strings.Repeat("línea\n", 2000)
	got := ToolOutputPreview(long)
	if n := len([]rune(got)); n != MaxResultPreviewRunes+1 || !strings.HasSuffix(got, "…") {
		t.Fatalf("len=%d suffix=%q", n, got[len(got)-3:])
	}
}
