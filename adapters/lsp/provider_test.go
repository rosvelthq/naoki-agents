package lsp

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
	res := p.Execute(tools.Call{Tool: "goto_definition", Params: map[string]interface{}{"path": "/x.go", "line": 1, "column": 1}})
	if res.Success {
		t.Error("expected failure when client is nil")
	}
}

func TestProvider_SystemPrompt_NilClient(t *testing.T) {
	p := NewProvider(nil)
	if got := p.SystemPrompt(); got != "" {
		t.Errorf("SystemPrompt() with nil client should be empty, got %q", got)
	}
}
