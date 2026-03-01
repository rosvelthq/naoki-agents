package tools

import (
	"path/filepath"
	"testing"
)

// fakeProvider returns a minimal Provider for testing (read_file, done).
func fakeProvider() Provider {
	return &fakeProviderImpl{
		specs: []Spec{
			{
				Name:        "read_file",
				Category:    "filesystem",
				Description: "Read a file.",
				Parameters: []Param{
					{Name: "path", Type: "string", Description: "File path.", Required: true},
					{Name: "start_line", Type: "integer", Description: "First line."},
					{Name: "end_line", Type: "integer", Description: "Last line."},
				},
			},
			{
				Name:        "done",
				Category:    "agent",
				Description: "Finish.",
				Parameters: []Param{
					{Name: "summary", Type: "string", Description: "Summary.", Required: true},
				},
			},
			{
				Name:        "bash",
				Category:    "shell",
				Description: "Run command.",
				Parameters: []Param{
					{Name: "command", Type: "string", Description: "Command.", Required: true},
					{Name: "working_dir", Type: "string", Description: "CWD."},
				},
			},
		},
	}
}

type fakeProviderImpl struct {
	specs []Spec
}

func (f *fakeProviderImpl) Specs() []Spec       { return f.specs }
func (f *fakeProviderImpl) Execute(call Call) Result { return Ok(call.Tool, "ok") }
func (f *fakeProviderImpl) SystemPrompt() string    { return "" }

func TestValidator_Allowlist(t *testing.T) {
	v := NewValidator(fakeProvider(), ValidatorOpts{})
	if err := v.Validate(Call{Tool: "read_file", Params: map[string]interface{}{"path": "x"}}); err != nil {
		t.Errorf("read_file should be allowed: %v", err)
	}
	if err := v.Validate(Call{Tool: "unknown_tool", Params: map[string]interface{}{}}); err == nil {
		t.Error("unknown tool should be rejected")
	}
	if err := v.Validate(Call{Tool: "", Params: map[string]interface{}{}}); err == nil {
		t.Error("empty tool should be rejected")
	}
}

func TestValidator_RequiredParams(t *testing.T) {
	v := NewValidator(fakeProvider(), ValidatorOpts{})
	if err := v.Validate(Call{Tool: "read_file", Params: map[string]interface{}{}}); err == nil {
		t.Error("missing required param path should be rejected")
	}
	if err := v.Validate(Call{Tool: "read_file", Params: map[string]interface{}{"path": "a.go"}}); err != nil {
		t.Errorf("valid read_file should pass: %v", err)
	}
	if err := v.Validate(Call{Tool: "done", Params: map[string]interface{}{}}); err == nil {
		t.Error("missing required param summary should be rejected")
	}
}

func TestValidator_UnknownParam(t *testing.T) {
	v := NewValidator(fakeProvider(), ValidatorOpts{})
	if err := v.Validate(Call{
		Tool:   "read_file",
		Params: map[string]interface{}{"path": "x", "unknown_key": "y"},
	}); err == nil {
		t.Error("unknown param should be rejected")
	}
}

func TestValidator_StringLengthLimit(t *testing.T) {
	opts := ValidatorOpts{MaxStringParamLen: 10}
	v := NewValidator(fakeProvider(), opts)
	if err := v.Validate(Call{
		Tool:   "read_file",
		Params: map[string]interface{}{"path": "short"},
	}); err != nil {
		t.Errorf("short path should pass: %v", err)
	}
	if err := v.Validate(Call{
		Tool:   "read_file",
		Params: map[string]interface{}{"path": "this_path_is_longer_than_ten_chars"},
	}); err == nil {
		t.Error("path over max length should be rejected")
	}
}

func TestValidator_PathNormalization_NoRoot(t *testing.T) {
	v := NewValidator(fakeProvider(), ValidatorOpts{})
	call := Call{
		Tool:   "read_file",
		Params: map[string]interface{}{"path": "foo/../bar"},
	}
	if err := v.Validate(call); err != nil {
		t.Errorf("path with .. and no root should pass: %v", err)
	}
	if call.Params["path"] != "bar" {
		t.Errorf("path should be cleaned to bar, got %q", call.Params["path"])
	}
}

func TestValidator_PathEscapeRoot(t *testing.T) {
	root := t.TempDir()
	v := NewValidator(fakeProvider(), ValidatorOpts{PathRoot: root})
	if err := v.Validate(Call{
		Tool:   "read_file",
		Params: map[string]interface{}{"path": filepath.Join("a", "b")},
	}); err != nil {
		t.Errorf("path under root should pass: %v", err)
	}
	if err := v.Validate(Call{
		Tool:   "read_file",
		Params: map[string]interface{}{"path": "../../etc/passwd"},
	}); err == nil {
		t.Error("path escaping root should be rejected")
	}
}

func TestNormalizePathInRoot(t *testing.T) {
	root := t.TempDir()
	// Empty root: just clean
	out, err := normalizePathInRoot("foo/../bar", "")
	if err != nil {
		t.Fatal(err)
	}
	if out != "bar" {
		t.Errorf("got %q", out)
	}
	// With root: path under root
	out, err = normalizePathInRoot("sub/file", root)
	if err != nil {
		t.Fatal(err)
	}
	if !filepath.IsAbs(out) {
		t.Errorf("expected absolute path, got %q", out)
	}
	// Escape
	_, err = normalizePathInRoot("..", root)
	if err == nil {
		t.Error("expected error for ..")
	}
}
