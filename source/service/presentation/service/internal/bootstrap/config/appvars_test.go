package config_test

import (
	"testing"

	"naokiagents/service/core/domain/appvars"
	"naokiagents/service/presentation/service/internal/bootstrap/config"
	"naokiagents/service/presentation/service/internal/bootstrap/env"
)

func TestReloadSecretComesOnlyFromProcessEnvironment(t *testing.T) {
	t.Setenv("INTERNAL__APPVARS__RELOAD_SECRET", "boot-secret")
	registry := appvars.NewRegistry()
	if err := registry.Replace(appvars.SnapshotData{Entries: map[string]appvars.Entry{
		"INTERNAL:APPVARS:RELOAD_SECRET": {Value: "overlay-secret", Override: true},
	}}); err != nil {
		t.Fatal(err)
	}
	env.SetRegistry(registry)
	t.Cleanup(func() { env.SetRegistry(appvars.NewRegistry()) })

	boot := config.LoadBoot()
	if boot.Appvars.ReloadSecret != "boot-secret" {
		t.Fatalf("boot secret=%q", boot.Appvars.ReloadSecret)
	}
	full, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if full.Appvars.ReloadSecret != "boot-secret" {
		t.Fatalf("full secret=%q", full.Appvars.ReloadSecret)
	}
}
