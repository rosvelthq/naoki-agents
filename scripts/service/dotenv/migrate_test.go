package main

import "testing"

func TestMigrateEnvMap_uppercasesKeys(t *testing.T) {
	got := migrateEnvMap(map[string]string{
		"presentation_api__port":    "9090",
		" INTERNAL__CHAT__ENABLED ": "true",
	})
	if got["PRESENTATION_API__PORT"] != "9090" {
		t.Fatalf("got %#v", got)
	}
	if got["INTERNAL__CHAT__ENABLED"] != "true" {
		t.Fatalf("INTERNAL__CHAT__ENABLED = %q", got["INTERNAL__CHAT__ENABLED"])
	}
}

func TestMigrateEnvMap_empty(t *testing.T) {
	got := migrateEnvMap(nil)
	if len(got) != 0 {
		t.Fatalf("got %#v", got)
	}
}
