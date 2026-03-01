package parse

import (
	"testing"
)

func TestExtractJSON_RawJSON(t *testing.T) {
	raw := `{"tool": "read_file", "params": {"path": "x"}}`
	out := ExtractJSON(raw)
	if out != raw {
		t.Errorf("raw JSON: got %q", out)
	}
}

func TestExtractJSON_JsonBlock(t *testing.T) {
	raw := "```json\n{\"tool\": \"done\", \"params\": {\"summary\": \"ok\"}}\n```"
	out := ExtractJSON(raw)
	want := `{"tool": "done", "params": {"summary": "ok"}}`
	if out != want {
		t.Errorf("got %q, want %q", out, want)
	}
}

func TestExtractJSON_PlainCodeBlock(t *testing.T) {
	raw := "```\n{\"tool\": \"bash\"}\n```"
	out := ExtractJSON(raw)
	want := `{"tool": "bash"}`
	if out != want {
		t.Errorf("got %q, want %q", out, want)
	}
}

func TestExtractJSON_NoMatchReturnsTrimmedRaw(t *testing.T) {
	raw := "  {\"a\": 1}  "
	out := ExtractJSON(raw)
	want := `{"a": 1}`
	if out != want {
		t.Errorf("got %q, want %q", out, want)
	}
}

func TestExtractJSON_EmptyString(t *testing.T) {
	out := ExtractJSON("")
	if out != "" {
		t.Errorf("got %q", out)
	}
}
