package mcp

import (
	"codara/core/lib/tools"
	"testing"
)

func TestProvider_NilClient_NoSpecs(t *testing.T) {
	p := NewProvider(nil)
	if got := p.Specs(); len(got) != 0 {
		t.Errorf("Specs() with nil client should be empty, got %d", len(got))
	}
}

func TestProvider_NilClient_Execute(t *testing.T) {
	p := NewProvider(nil)
	res := p.Execute(tools.Call{Tool: "mcp_connect", Params: map[string]interface{}{"name": "test", "command": "echo"}})
	if res.Success {
		t.Error("expected failure when client is nil")
	}
	if res.Output != "MCP not configured" {
		t.Errorf("unexpected output: %q", res.Output)
	}
}

func TestProvider_SystemPrompt_NilClient(t *testing.T) {
	p := NewProvider(nil)
	if got := p.SystemPrompt(); got != "" {
		t.Errorf("SystemPrompt() with nil client should be empty, got %q", got)
	}
}

func TestProvider_Specs_Count(t *testing.T) {
	p := NewProvider(NewClient())
	specs := p.Specs()
	if len(specs) != 3 {
		t.Errorf("expected 3 specs, got %d", len(specs))
	}
	names := map[string]bool{}
	for _, s := range specs {
		names[s.Name] = true
	}
	for _, want := range []string{"mcp_connect", "mcp_list_tools", "mcp_call_tool"} {
		if !names[want] {
			t.Errorf("missing spec %q", want)
		}
	}
}

func TestProvider_UnknownTool(t *testing.T) {
	p := NewProvider(NewClient())
	res := p.Execute(tools.Call{Tool: "mcp_unknown", Params: map[string]interface{}{}})
	if res.Success {
		t.Error("expected failure for unknown tool")
	}
}

func TestProvider_Connect_MissingParams(t *testing.T) {
	p := NewProvider(NewClient())
	res := p.Execute(tools.Call{Tool: "mcp_connect", Params: map[string]interface{}{}})
	if res.Success {
		t.Error("expected failure when name is missing")
	}
	res = p.Execute(tools.Call{Tool: "mcp_connect", Params: map[string]interface{}{"name": "x"}})
	if res.Success {
		t.Error("expected failure when command is missing")
	}
}

func TestProvider_ListTools_NoServers(t *testing.T) {
	p := NewProvider(NewClient())
	res := p.Execute(tools.Call{Tool: "mcp_list_tools", Params: map[string]interface{}{}})
	if !res.Success {
		t.Errorf("expected success for empty list, got: %s", res.Output)
	}
	if res.Output != "No MCP servers connected. Use mcp_connect first." {
		t.Errorf("unexpected output: %q", res.Output)
	}
}

func TestProvider_CallTool_MissingParams(t *testing.T) {
	p := NewProvider(NewClient())
	res := p.Execute(tools.Call{Tool: "mcp_call_tool", Params: map[string]interface{}{}})
	if res.Success {
		t.Error("expected failure when server is missing")
	}
	res = p.Execute(tools.Call{Tool: "mcp_call_tool", Params: map[string]interface{}{"server": "x"}})
	if res.Success {
		t.Error("expected failure when tool is missing")
	}
}

func TestProvider_CallTool_BadJSON(t *testing.T) {
	p := NewProvider(NewClient())
	res := p.Execute(tools.Call{Tool: "mcp_call_tool", Params: map[string]interface{}{
		"server":    "x",
		"tool":      "y",
		"arguments": "not-json",
	}})
	if res.Success {
		t.Error("expected failure for bad arguments JSON")
	}
}

func TestProvider_CallTool_NotConnected(t *testing.T) {
	p := NewProvider(NewClient())
	res := p.Execute(tools.Call{Tool: "mcp_call_tool", Params: map[string]interface{}{
		"server":    "nonexistent",
		"tool":      "some_tool",
		"arguments": "{}",
	}})
	if res.Success {
		t.Error("expected failure for non-connected server")
	}
}

func TestProvider_SystemPrompt_WithClient(t *testing.T) {
	p := NewProvider(NewClient())
	prompt := p.SystemPrompt()
	if prompt == "" {
		t.Error("expected non-empty system prompt")
	}
	for _, want := range []string{"mcp_connect", "mcp_list_tools", "mcp_call_tool"} {
		if !containsStr(prompt, want) {
			t.Errorf("system prompt missing %q", want)
		}
	}
}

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

func containsStr(s, sub string) bool {
	return len(s) >= len(sub) && (s == sub || len(s) > 0 && containsSubstring(s, sub))
}

func containsSubstring(s, sub string) bool {
	for i := 0; i <= len(s)-len(sub); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}
