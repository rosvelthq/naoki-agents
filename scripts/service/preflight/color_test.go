package main

import (
	"os"
	"strings"
	"testing"
)

func TestColorEnabled_noColor(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	if colorEnabled() {
		t.Fatal("expected color off with NO_COLOR")
	}
}

func TestColorEnabled_force(t *testing.T) {
	os.Unsetenv("NO_COLOR")
	t.Setenv("FORCE_COLOR", "1")
	if !colorEnabled() {
		t.Fatal("expected color on with FORCE_COLOR=1")
	}
}

func TestHighlightMsg_termsAndQuotes(t *testing.T) {
	t.Setenv("FORCE_COLOR", "1")
	os.Unsetenv("NO_COLOR")
	got := highlightMsg(`EXTERNALS__GITHUB__PRIVATE_KEY_PATH "/tmp/key.pem" missing in .env`)
	if !strings.Contains(got, "\033[") {
		t.Fatalf("expected ANSI highlights, got %q", got)
	}
	if strings.Count(got, "EXTERNALS__GITHUB__PRIVATE_KEY_PATH") != 1 {
		t.Fatal("term should appear once")
	}
}

func TestHighlightErr_usesRedOnly(t *testing.T) {
	t.Setenv("FORCE_COLOR", "1")
	os.Unsetenv("NO_COLOR")
	got := highlightErr("presentation .env file is missing at /tmp/service/.env — copy source/service/.env.example to .env")
	if !strings.Contains(got, "\033[31m") {
		t.Fatalf("expected red highlights, got %q", got)
	}
	if strings.Contains(got, "\033[33m") || strings.Contains(got, "\033[36m") {
		t.Fatalf("errors must not use yellow/cyan: %q", got)
	}
}

func TestHighlightMsg_noColor(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	raw := "presentation .env file"
	if got := highlightMsg(raw); got != raw {
		t.Fatalf("got %q", got)
	}
}

func TestReplaceUnpainted_skipsANSI(t *testing.T) {
	t.Setenv("FORCE_COLOR", "1")
	os.Unsetenv("NO_COLOR")
	inner := paint(ansiYellow, ".env")
	s := "ok " + inner + " done"
	got := replaceUnpainted(s, ".env", paint(ansiYellow, "X"))
	if strings.Contains(got, "X") {
		t.Fatalf("should not replace inside painted span: %q", got)
	}
}

func TestHighlightTerms_order(t *testing.T) {
	t.Setenv("FORCE_COLOR", "1")
	os.Unsetenv("NO_COLOR")
	got := highlightMsg("copy .env.example not .env")
	if !strings.Contains(got, ".env.example") {
		t.Fatal(got)
	}
}
