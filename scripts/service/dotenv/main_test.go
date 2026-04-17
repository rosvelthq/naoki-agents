package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPresentationDotenvPath(t *testing.T) {
	got := presentationDotenvPath("/repo")
	want := filepath.Join("/repo", "source", "service", "presentation", "service", ".env")
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestParseEnvLines(t *testing.T) {
	raw := `
export ANON_KEY='abc'
PUBLISHABLE_KEY="pub"
FOO=plain
`
	m := parseEnvLines(raw)
	if m["ANON_KEY"] != "abc" {
		t.Fatalf("ANON_KEY = %q", m["ANON_KEY"])
	}
	if m["PUBLISHABLE_KEY"] != "pub" {
		t.Fatalf("PUBLISHABLE_KEY = %q", m["PUBLISHABLE_KEY"])
	}
	if m["FOO"] != "plain" {
		t.Fatalf("FOO = %q", m["FOO"])
	}
}

func TestParseEnvLines_spacesCommentsAndHashInQuotes(t *testing.T) {
	tests := []struct {
		line string
		key  string
		want string
	}{
		{`export ENV= "asd" # A random comment`, "ENV", "asd"},
		{`export ENV= " # asd" # A random comment`, "ENV", " # asd"},
		{`URL=http://host#frag`, "URL", "http://host#frag"},
		{`U=http://host # tail is stripped as comment`, "U", "http://host"},
		{`X=plain # c`, "X", "plain"},
		{`Y = spaced `, "Y", "spaced"},
	}
	for _, tc := range tests {
		m := parseEnvLines(tc.line)
		if got := m[tc.key]; got != tc.want {
			t.Fatalf("line %q: %s = %q, want %q", tc.line, tc.key, got, tc.want)
		}
	}
}

func TestParseDotenvFile_missingIsEmpty(t *testing.T) {
	m, err := parseDotenvFile(filepath.Join(t.TempDir(), "missing"))
	if err != nil {
		t.Fatal(err)
	}
	if len(m) != 0 {
		t.Fatalf("got %#v", m)
	}
}

func TestParseDotenvFile_readsFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, ".env")
	if err := os.WriteFile(path, []byte("FOO=bar\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	m, err := parseDotenvFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if m["FOO"] != "bar" {
		t.Fatalf("FOO = %q", m["FOO"])
	}
}
