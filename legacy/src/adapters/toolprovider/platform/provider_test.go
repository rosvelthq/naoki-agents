package platform_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"naokiagents/adapters/toolprovider/platform"
	"naokiagents/core/domain/tool"
)

type noopRunner struct{}

func (noopRunner) Run(_ context.Context, _ string, _ string, _ ...string) (string, error) {
	return "", nil
}

func TestProviderExecute_ErrorFormat(t *testing.T) {
	p := platform.New("/tmp", noopRunner{})

	def := tool.Tool{Name: "test_tool", Description: "test"}
	_ = p.Register(def, func(_ context.Context, _ json.RawMessage) (string, error) {
		return "", errors.New("something broke")
	})

	result, err := p.Execute(context.Background(), "test_tool", json.RawMessage(`{}`))
	if err != nil {
		t.Fatalf("Execute() returned error: %v", err)
	}
	if result.Success {
		t.Error("expected Success=false")
	}
	if !strings.HasPrefix(result.Error, "[tool-error] test_tool: ") {
		t.Errorf("expected formatted error, got %q", result.Error)
	}
}

func TestProviderExecute_Truncation(t *testing.T) {
	p := platform.New("/tmp", noopRunner{})

	bigOutput := strings.Repeat("x", 50_000)
	def := tool.Tool{Name: "big_tool", Description: "test"}
	_ = p.Register(def, func(_ context.Context, _ json.RawMessage) (string, error) {
		return bigOutput, nil
	})

	result, err := p.Execute(context.Background(), "big_tool", json.RawMessage(`{}`))
	if err != nil {
		t.Fatalf("Execute() returned error: %v", err)
	}
	if !result.Success {
		t.Error("expected Success=true")
	}
	if !strings.Contains(result.Output, "[truncated") {
		t.Error("expected truncation marker in large output")
	}
	if len(result.Output) > tool.MaxToolOutputLen+200 { // marker adds some chars
		t.Errorf("output too large: %d chars", len(result.Output))
	}
}

func TestProviderExecute_SmallOutput(t *testing.T) {
	p := platform.New("/tmp", noopRunner{})

	def := tool.Tool{Name: "small_tool", Description: "test"}
	_ = p.Register(def, func(_ context.Context, _ json.RawMessage) (string, error) {
		return "ok", nil
	})

	result, err := p.Execute(context.Background(), "small_tool", json.RawMessage(`{}`))
	if err != nil {
		t.Fatalf("Execute() returned error: %v", err)
	}
	if result.Output != "ok" {
		t.Errorf("expected unchanged output, got %q", result.Output)
	}
}
