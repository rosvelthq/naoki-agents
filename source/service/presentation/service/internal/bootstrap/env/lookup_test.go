package env

import (
	"strings"
	"testing"
)

func TestResolveKey_colonSections(t *testing.T) {
	got := ResolveKey("INTERNAL:CHAT:ENABLED")
	if got != "INTERNAL__CHAT__ENABLED" {
		t.Fatalf("got %q", got)
	}
}

func TestResolveKey_passthrough(t *testing.T) {
	got := ResolveKey("INTERNAL__CHAT__ENABLED")
	if got != "INTERNAL__CHAT__ENABLED" {
		t.Fatalf("got %q", got)
	}
}

func TestGetString_colonAlias(t *testing.T) {
	t.Setenv("INTERNAL__CHAT__ENABLED", "true")

	got := GetString("INTERNAL:CHAT:ENABLED").Default("false")
	if got != "true" {
		t.Fatalf("got %q", got)
	}
}

func TestGetString_colonUnsetUsesDefault(t *testing.T) {
	got := GetString("INTERNAL:CHAT:MISSING").Default("fallback")
	if got != "fallback" {
		t.Fatalf("got %q", got)
	}
}

func TestGetBool_colonAlias(t *testing.T) {
	t.Setenv("PRESENTATION__WORKERS__EXECUTION__WORKERS", "2")

	n, err := GetInt("PRESENTATION:WORKERS:EXECUTION:WORKERS").NonNegativeDefault(1)
	if err != nil {
		t.Fatal(err)
	}
	if n != 2 {
		t.Fatalf("got %d", n)
	}
}

func TestLookupEnv_prefersCanonicalKey(t *testing.T) {
	t.Setenv("INTERNAL__CHAT__DEFAULT_MODEL", "m1")

	got := GetString("INTERNAL:CHAT:DEFAULT_MODEL").Default("")
	if got != "m1" {
		t.Fatalf("got %q", got)
	}
}

func TestGetString_whitespaceOnlyUnset(t *testing.T) {
	t.Setenv("INTERNAL__CHAT__ENABLED", "   ")

	got := GetString("INTERNAL:CHAT:ENABLED").Default("false")
	if got != "false" {
		t.Fatalf("got %q", got)
	}
}

func TestResolveKey_emptySegmentsCollapsed(t *testing.T) {
	if strings.Contains(ResolveKey("A::B"), "::") {
		t.Fatalf("unexpected colons in %q", ResolveKey("A::B"))
	}
}
