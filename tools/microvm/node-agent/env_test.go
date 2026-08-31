package main

import "testing"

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

func TestAttachBootEnv_IgnoresClientEnv(t *testing.T) {
	req := execReq{
		Command: []string{"true"},
		Env:     map[string]string{"EVIL": "1"},
	}
	got := attachBootEnv(req, map[string]string{"PORT": "8080"})
	if _, ok := got.Env["EVIL"]; ok {
		t.Fatal("client env must be ignored")
	}
	if got.Env["PORT"] != "8080" {
		t.Fatalf("PORT=%q", got.Env["PORT"])
	}
}
