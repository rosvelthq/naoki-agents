package main

import (
	"os"
	"path/filepath"
	"testing"

	"gopkg.in/yaml.v3"
)

func TestParseFormatDirective(t *testing.T) {
	tests := []struct {
		line    string
		want    configFormat
		wantOK  bool
		wantErr bool
	}{
		{"# FORMAT: YAML", formatYAML, true, false},
		{"# format: dotenv", formatDOTENV, true, false},
		{"# FORMAT: SHEXPORT", formatSHEXPORT, true, false},
		{"# Copy to .env", "", false, false},
		{"# FORMAT: XML", "", false, true},
	}
	for _, tc := range tests {
		got, ok, err := parseFormatDirective(tc.line)
		if tc.wantErr {
			if err == nil {
				t.Fatalf("%q: expected error", tc.line)
			}
			continue
		}
		if err != nil {
			t.Fatalf("%q: %v", tc.line, err)
		}
		if ok != tc.wantOK || got != tc.want {
			t.Fatalf("%q: got (%q, %v)", tc.line, got, ok)
		}
	}
}

func TestParseConfigFile_dotenvRetrocompatNoHeader(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, ".env")
	raw := "FOO=bar\n# comment\nBAZ=1\n"
	if err := os.WriteFile(path, []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	m, err := parseConfigFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if m["FOO"] != "bar" || m["BAZ"] != "1" {
		t.Fatalf("%#v", m)
	}
}

func TestParseConfigFile_shexportHeader(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, ".env")
	raw := "# FORMAT: SHEXPORT\nexport FOO=\"bar\"\n"
	if err := os.WriteFile(path, []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	m, err := parseConfigFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if m["FOO"] != "bar" {
		t.Fatalf("FOO = %q", m["FOO"])
	}
}

func TestParseConfigFile_yamlNestedRoots(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	raw := `# FORMAT: YAML
PRESENTATION:
    API:
        PORT: 8080
    WORKERS:
        EXECUTION:
            WORKERS: 2
INTERNAL:
    CHAT:
        ENABLED: true
        DEFAULT_MODEL: deepseek/deepseek-v4-flash
EXTERNALS:
    SUPABASE:
        URL: http://127.0.0.1:11021
        PUBLISHABLE_KEY: pk
`
	if err := os.WriteFile(path, []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	m, err := parseConfigFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if m["PRESENTATION__API__PORT"] != "8080" {
		t.Fatalf("PRESENTATION__API__PORT = %q", m["PRESENTATION__API__PORT"])
	}
	if m["INTERNAL__CHAT__ENABLED"] != "true" {
		t.Fatalf("INTERNAL__CHAT__ENABLED = %q", m["INTERNAL__CHAT__ENABLED"])
	}
	if m["INTERNAL__CHAT__DEFAULT_MODEL"] != "deepseek/deepseek-v4-flash" {
		t.Fatalf("model = %q", m["INTERNAL__CHAT__DEFAULT_MODEL"])
	}
	if m["PRESENTATION__WORKERS__EXECUTION__WORKERS"] != "2" {
		t.Fatalf("WORKERS = %q", m["PRESENTATION__WORKERS__EXECUTION__WORKERS"])
	}
	if m["EXTERNALS__SUPABASE__URL"] != "http://127.0.0.1:11021" {
		t.Fatalf("EXTERNALS__SUPABASE__URL = %q", m["EXTERNALS__SUPABASE__URL"])
	}
	if m["EXTERNALS__SUPABASE__PUBLISHABLE_KEY"] != "pk" {
		t.Fatalf("EXTERNALS__SUPABASE__PUBLISHABLE_KEY = %q", m["EXTERNALS__SUPABASE__PUBLISHABLE_KEY"])
	}
}

func TestYamlKeySegments_splitsDoubleUnderscore(t *testing.T) {
	node := &yaml.Node{Kind: yaml.ScalarNode, Value: "PUBLISHABLE__KEY"}
	segs, err := yamlKeySegments(node)
	if err != nil {
		t.Fatal(err)
	}
	if len(segs) != 2 || segs[0] != "PUBLISHABLE" || segs[1] != "KEY" {
		t.Fatalf("got %#v", segs)
	}
}

func TestEnvKeyFromPath(t *testing.T) {
	got := envKeyFromPath([]string{"INTERNAL", "CHAT", "MAX_HISTORY_TOKENS"})
	if got != "INTERNAL__CHAT__MAX_HISTORY_TOKENS" {
		t.Fatalf("got %q", got)
	}
}
