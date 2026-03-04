package mcptools

import "testing"

func TestSplitArgs(t *testing.T) {
	tests := []struct {
		input string
		want  []string
	}{
		{"", nil},
		{"hello", []string{"hello"}},
		{"hello world", []string{"hello", "world"}},
		{`"hello world" foo`, []string{"hello world", "foo"}},
		{`-y @modelcontextprotocol/server-filesystem /tmp`, []string{"-y", "@modelcontextprotocol/server-filesystem", "/tmp"}},
	}
	for _, tt := range tests {
		got := splitArgs(tt.input)
		if len(got) != len(tt.want) {
			t.Errorf("splitArgs(%q) = %v, want %v", tt.input, got, tt.want)
			continue
		}
		for i := range got {
			if got[i] != tt.want[i] {
				t.Errorf("splitArgs(%q)[%d] = %q, want %q", tt.input, i, got[i], tt.want[i])
			}
		}
	}
}

func TestFormatCallResponse(t *testing.T) {
	resp := &ToolCallResponse{
		Content: []Content{
			{Type: "text", Text: "hello"},
			{Type: "text", Text: "world"},
		},
	}
	got := formatCallResponse(resp)
	if got != "hello\nworld" {
		t.Errorf("formatCallResponse = %q, want %q", got, "hello\nworld")
	}
}

func TestFormatCallResponse_Nil(t *testing.T) {
	if got := formatCallResponse(nil); got != "(no output)" {
		t.Errorf("formatCallResponse(nil) = %q, want %q", got, "(no output)")
	}
}
