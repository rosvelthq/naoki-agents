package env

import (
	"testing"

	"naokiagents/service/core/domain/appvars"
)

func replaceTestOverlay(t *testing.T, entries map[string]OverlayEntry) {
	t.Helper()
	registry := appvars.NewRegistry()
	SetRegistry(registry)
	t.Cleanup(func() { SetRegistry(appvars.NewRegistry()) })
	if err := registry.Replace(appvars.SnapshotData{Entries: entries}); err != nil {
		t.Fatal(err)
	}
}

func TestOverlay_fillsWhenProcessEnvUnset(t *testing.T) {
	replaceTestOverlay(t, map[string]OverlayEntry{
		"EXTERNALS:LLMS:DEEPSEEK:BASE_URL": {Value: "https://api.deepseek.com"},
	})
	got := GetString("EXTERNALS:LLMS:DEEPSEEK:BASE_URL").Default("")
	if got != "https://api.deepseek.com" {
		t.Fatalf("got %q", got)
	}
}

func TestOverlay_processEnvWinsWhenOverrideFalse(t *testing.T) {
	t.Setenv("EXTERNALS__LLMS__DEEPSEEK__BASE_URL", "https://from-env.example")
	replaceTestOverlay(t, map[string]OverlayEntry{
		"EXTERNALS:LLMS:DEEPSEEK:BASE_URL": {Value: "https://from-apv.example", Override: false},
	})
	got := GetString("EXTERNALS:LLMS:DEEPSEEK:BASE_URL").Default("")
	if got != "https://from-env.example" {
		t.Fatalf("got %q", got)
	}
}

func TestOverlay_overrideTrueBeatsProcessEnv(t *testing.T) {
	t.Setenv("EXTERNALS__LLMS__DEEPSEEK__BASE_URL", "https://from-env.example")
	replaceTestOverlay(t, map[string]OverlayEntry{
		"EXTERNALS:LLMS:DEEPSEEK:BASE_URL": {Value: "https://from-apv.example", Override: true},
	})
	got := GetString("EXTERNALS:LLMS:DEEPSEEK:BASE_URL").Default("")
	if got != "https://from-apv.example" {
		t.Fatalf("got %q", got)
	}
}

func TestOverlay_dropsSecretPrefix(t *testing.T) {
	replaceTestOverlay(t, map[string]OverlayEntry{
		"EXTERNALS:LLMS:DEEPSEEK:API_KEY": {Value: "secret:cipher"},
	})
	got := GetString("EXTERNALS:LLMS:DEEPSEEK:API_KEY").Default("missing")
	if got != "missing" {
		t.Fatalf("got %q", got)
	}
}
