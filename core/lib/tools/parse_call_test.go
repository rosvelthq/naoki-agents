package tools

import (
	"testing"
)

func TestParseCall_ValidJSON(t *testing.T) {
	raw := `{"tool": "read_file", "params": {"path": "main.go"}}`
	call, err := ParseCall(raw)
	if err != nil {
		t.Fatalf("ParseCall: %v", err)
	}
	if call.Tool != "read_file" {
		t.Errorf("Tool: got %q", call.Tool)
	}
	if call.Params["path"] != "main.go" {
		t.Errorf("Params[path]: got %v", call.Params["path"])
	}
}

func TestParseCall_MissingTool(t *testing.T) {
	raw := `{"params": {"path": "x"}}`
	_, err := ParseCall(raw)
	if err == nil {
		t.Error("expected error for missing tool")
	}
	if err != nil && err.Error() == "" {
		t.Error("error should mention missing tool")
	}
}

func TestParseCall_NilParamsInitialized(t *testing.T) {
	raw := `{"tool": "done"}`
	call, err := ParseCall(raw)
	if err != nil {
		t.Fatalf("ParseCall: %v", err)
	}
	if call.Params == nil {
		t.Error("Params should be initialized to non-nil map")
	}
	if len(call.Params) != 0 {
		t.Errorf("Params should be empty, got %v", call.Params)
	}
}

func TestParseCall_MarkdownWrappedJSON(t *testing.T) {
	raw := "Here is the response:\n```json\n{\"tool\": \"bash\", \"params\": {\"command\": \"ls\"}}\n```"
	call, err := ParseCall(raw)
	if err != nil {
		t.Fatalf("ParseCall: %v", err)
	}
	if call.Tool != "bash" {
		t.Errorf("Tool: got %q", call.Tool)
	}
	if call.Params["command"] != "ls" {
		t.Errorf("Params[command]: got %v", call.Params["command"])
	}
}

func TestParseCall_InvalidJSON(t *testing.T) {
	raw := `{tool: read_file}`
	_, err := ParseCall(raw)
	if err == nil {
		t.Error("expected error for invalid JSON")
	}
}
