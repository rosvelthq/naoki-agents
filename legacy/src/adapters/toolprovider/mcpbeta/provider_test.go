package mcpbeta

import (
	"encoding/json"
	"testing"
)

func TestListTools(t *testing.T) {
	p := New(nil)
	tools := p.ListTools()

	expected := map[string]bool{
		"mcp_list_servers": false,
		"mcp_connect":      false,
		"mcp_disconnect":   false,
		"mcp_list_tools":   false,
		"mcp_call_tool":    false,
	}

	for _, tool := range tools {
		if _, ok := expected[tool.Name]; ok {
			expected[tool.Name] = true
		}
	}

	for name, found := range expected {
		if !found {
			t.Errorf("missing meta-tool: %s", name)
		}
	}
}

func TestListServersNoConfig(t *testing.T) {
	p := New(nil)
	result, err := p.listServers()
	if err != nil {
		t.Fatal(err)
	}
	if !result.Success {
		t.Error("expected success")
	}
}

func TestListServersWithConfig(t *testing.T) {
	p := New(map[string]ServerConfig{
		"test-server":  {Command: "echo", Disabled: false},
		"disabled-srv": {Command: "echo", Disabled: true},
	})

	result, err := p.listServers()
	if err != nil {
		t.Fatal(err)
	}
	if !result.Success {
		t.Error("expected success")
	}
}

func TestConnectUnknownServer(t *testing.T) {
	p := New(map[string]ServerConfig{})
	result, err := p.connect(nil, json.RawMessage(`{"server":"nope"}`))
	if err != nil {
		t.Fatal(err)
	}
	if result.Success {
		t.Error("expected failure for unknown server")
	}
}

func TestConnectDisabledServer(t *testing.T) {
	p := New(map[string]ServerConfig{
		"srv": {Command: "echo", Disabled: true},
	})
	result, err := p.connect(nil, json.RawMessage(`{"server":"srv"}`))
	if err != nil {
		t.Fatal(err)
	}
	if result.Success {
		t.Error("expected failure for disabled server")
	}
}

func TestDisconnectNotConnected(t *testing.T) {
	p := New(nil)
	result, err := p.disconnect(json.RawMessage(`{"server":"nope"}`))
	if err != nil {
		t.Fatal(err)
	}
	if !result.Success {
		t.Error("expected success for no-op disconnect")
	}
}
