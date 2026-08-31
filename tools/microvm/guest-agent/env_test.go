package main

import (
	"os"
	"strings"
	"testing"
)

func TestMergeEnviron_OverridesWin(t *testing.T) {
	got := mergeEnviron(
		[]string{"PATH=/bin", "FOO=old", "HOME=/root"},
		map[string]string{"FOO": "new", "PORT": "3000"},
	)
	m := map[string]string{}
	for _, kv := range got {
		k, v, _ := strings.Cut(kv, "=")
		m[k] = v
	}
	if m["FOO"] != "new" || m["PORT"] != "3000" || m["PATH"] != "/bin" {
		t.Fatalf("got %#v", m)
	}
}

func TestMergeEnviron_SkipsBadKeys(t *testing.T) {
	got := mergeEnviron(nil, map[string]string{"": "x", "BAD=KEY": "y", "OK": "z"})
	if len(got) != 1 || got[0] != "OK=z" {
		t.Fatalf("got %#v", got)
	}
}

func TestCommandEnviron_InjectsDefaultPATH(t *testing.T) {
	// Simulate Firecracker init: no PATH in the process environment.
	t.Setenv("PATH", "")
	_ = os.Unsetenv("PATH")

	got := commandEnviron(nil)
	m := map[string]string{}
	for _, kv := range got {
		k, v, _ := strings.Cut(kv, "=")
		m[k] = v
	}
	if m["PATH"] != defaultPath {
		t.Fatalf("PATH=%q want %q", m["PATH"], defaultPath)
	}
}
