package tool_test

import (
	"testing"

	"naokiagents/core/domain/tool"
)

func TestAllReadOnly_True(t *testing.T) {
	tools := []tool.Tool{
		{Name: "read_file", ReadOnly: true},
		{Name: "search_files", ReadOnly: true},
	}
	if !tool.AllReadOnly(tools) {
		t.Error("expected true for all read-only tools")
	}
}

func TestAllReadOnly_False(t *testing.T) {
	tools := []tool.Tool{
		{Name: "read_file", ReadOnly: true},
		{Name: "write_file", ReadOnly: false},
	}
	if tool.AllReadOnly(tools) {
		t.Error("expected false when one tool is mutating")
	}
}

func TestAllReadOnly_Empty(t *testing.T) {
	if !tool.AllReadOnly(nil) {
		t.Error("expected true for empty slice")
	}
}
