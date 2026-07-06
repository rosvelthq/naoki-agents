package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestNormalizeOCIRegistryHost(t *testing.T) {
	tests := []struct {
		in, want string
	}{
		{"127.0.0.1:11032", "127.0.0.1:11032"},
		{"http://127.0.0.1:11032", "127.0.0.1:11032"},
		{"https://127.0.0.1:11032/v2/", "127.0.0.1:11032"},
	}
	for _, tc := range tests {
		if got := normalizeOCIRegistryHost(tc.in); got != tc.want {
			t.Fatalf("%q: got %q want %q", tc.in, got, tc.want)
		}
	}
}

func TestDockerEngineRegistryExample(t *testing.T) {
	got := dockerEngineRegistryExample("127.0.0.1:11032")
	for _, want := range []string{
		`"insecure-registries": [`,
		`"127.0.0.1:11032"`,
		`"defaultKeepStorage": "20GB"`,
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("example missing %q:\n%s", want, got)
		}
	}
}

func TestDockerIndexConfig_insecureEntry(t *testing.T) {
	raw := `{"127.0.0.1:11032":{"Name":"127.0.0.1:11032","Secure":false},"docker.io":{"Name":"docker.io","Secure":true}}`
	var configs map[string]dockerIndexConfig
	if err := json.Unmarshal([]byte(raw), &configs); err != nil {
		t.Fatal(err)
	}
	cfg, ok := configs["127.0.0.1:11032"]
	if !ok || cfg.Secure {
		t.Fatalf("expected insecure registry entry, got %+v", cfg)
	}
}
