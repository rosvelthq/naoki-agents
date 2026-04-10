package tool_test

import (
	"encoding/json"
	"testing"

	"naokiagents/core/domain/tool"
)

func TestRegistryRegisterAndGet(t *testing.T) {
	r := tool.NewRegistry()

	tl := tool.Tool{
		Name:        "read_file",
		Description: "Read a file",
		Parameters:  tool.NewParameterSchema(json.RawMessage(`{"type":"object"}`)),
	}

	if err := r.Register(tl); err != nil {
		t.Fatalf("Register() error = %v", err)
	}

	got, ok := r.Get("read_file")
	if !ok {
		t.Fatal("Get() returned false")
	}
	if got.Name != "read_file" {
		t.Errorf("name = %s, want read_file", got.Name)
	}
}

func TestRegistryDuplicateRegister(t *testing.T) {
	r := tool.NewRegistry()
	tl := tool.Tool{Name: "read_file"}

	_ = r.Register(tl)
	if err := r.Register(tl); err == nil {
		t.Error("duplicate Register() should fail")
	}
}

func TestRegistryGetMissing(t *testing.T) {
	r := tool.NewRegistry()
	_, ok := r.Get("nonexistent")
	if ok {
		t.Error("Get() for missing tool should return false")
	}
}

func TestRegistryList(t *testing.T) {
	r := tool.NewRegistry()
	_ = r.Register(tool.Tool{Name: "a"})
	_ = r.Register(tool.Tool{Name: "b"})

	list := r.List()
	if len(list) != 2 {
		t.Errorf("List() len = %d, want 2", len(list))
	}
}

func TestRegistryCount(t *testing.T) {
	r := tool.NewRegistry()
	if r.Count() != 0 {
		t.Errorf("empty registry count = %d", r.Count())
	}
	_ = r.Register(tool.Tool{Name: "a"})
	if r.Count() != 1 {
		t.Errorf("count = %d, want 1", r.Count())
	}
}

func TestBuilderBuild(t *testing.T) {
	schema := json.RawMessage(`{"type":"object","properties":{"path":{"type":"string"}}}`)

	reg, err := tool.NewRegistryBuilder().
		Add("read_file", "Read a file", schema).
		Add("write_file", "Write a file", schema).
		Build()

	if err != nil {
		t.Fatalf("Build() error = %v", err)
	}
	if reg.Count() != 2 {
		t.Errorf("registry count = %d, want 2", reg.Count())
	}
}

func TestBuilderDuplicateFails(t *testing.T) {
	_, err := tool.NewRegistryBuilder().
		Add("read_file", "Read a file", nil).
		Add("read_file", "Duplicate", nil).
		Build()

	if err == nil {
		t.Error("Build() with duplicate should fail")
	}
}
