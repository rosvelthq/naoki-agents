package main

import (
	"encoding/json"
	"testing"

	"naokiagents/services/ecosystem"
)

func TestCloneEnvMap_Independent(t *testing.T) {
	src := map[string]string{"PORT": "3000", "SECRET": "s"}
	got := cloneEnvMap(src)
	src["SECRET"] = "mutated"
	if got["SECRET"] != "s" {
		t.Fatalf("clone shared backing store: %q", got["SECRET"])
	}
}

func TestCloneEnvMap_Empty(t *testing.T) {
	if cloneEnvMap(nil) != nil || cloneEnvMap(map[string]string{}) != nil {
		t.Fatal("expected nil for empty")
	}
}

// TestAttachBootEnv_ClientEnvCannotReachThePod exercises the path an attacker
// would use: a crafted /exec body that carries an env map. The control-plane leg
// has no env field any more, so the value has nowhere to land — but the
// guarantee is worth asserting against the JSON rather than against the struct,
// because it is the JSON a caller controls.
func TestAttachBootEnv_ClientEnvCannotReachThePod(t *testing.T) {
	var req ecosystem.WireExecRequest
	body := `{"command":["true"],"workDir":"/workspace","env":{"EVIL":"1"}}`
	if err := json.Unmarshal([]byte(body), &req); err != nil {
		t.Fatalf("decode: %v", err)
	}

	got := attachBootEnv(req, map[string]string{"PORT": "8080"})
	if _, leaked := got.Env["EVIL"]; leaked {
		t.Fatal("client-supplied env reached the pod")
	}
	if len(got.Env) != 1 || got.Env["PORT"] != "8080" {
		t.Fatalf("pod env = %v, want only the boot snapshot", got.Env)
	}
	if got.WorkDir != "/workspace" || len(got.Argv) != 1 || got.Argv[0] != "true" {
		t.Fatalf("request fields changed: %#v", got)
	}
}

func TestAttachBootEnvUsesBootEnv(t *testing.T) {
	req := ecosystem.WireExecRequest{
		Argv:           []string{"true"},
		WorkDir:        "/workspace",
		TimeoutSeconds: 45,
	}
	got := attachBootEnv(req, map[string]string{"PORT": "8080"})
	if got.WorkDir != req.WorkDir || len(got.Argv) != 1 || got.Argv[0] != "true" {
		t.Fatalf("request fields changed: %#v", got)
	}
	if got.TimeoutSeconds != 45 {
		t.Fatalf("timeout dropped on the way to the pod: %d", got.TimeoutSeconds)
	}
	if got.Env["PORT"] != "8080" {
		t.Fatalf("PORT=%q", got.Env["PORT"])
	}
}

func TestOwnEnvironmentStillRejectsInvalidNamesAndNUL(t *testing.T) {
	for _, env := range []map[string]string{
		{"BAD-NAME": "value"}, {"1BAD": "value"}, {"": "value"},
		{"VALUE": "nul\x00value"}, {"BAD-NAME": "nul\x00value"}, {"NA\x00ME": "value"},
	} {
		if err := validateUnitInputs(ecosystem.WireUnitSpec{Name: "app", Env: env}); err == nil {
			t.Fatal("API environment accepted invalid input")
		}
		for key := range env {
			if _, err := runtimeEnvContents([]string{key}, env); err == nil {
				t.Fatal("runtime environment accepted invalid input")
			}
		}
	}
}
