package internal

import (
	"strings"
	"testing"
)

func TestBuildSystemPrompt_InvestigateAssertNoPreferredSkeleton(t *testing.T) {
	got := BuildSystemPrompt("acme/shop-api", "main", "shop-api", nil, "workspace")

	mustContain := []string{
		"Investigate, then assert",
		"compose files",
		"supabase/",
		"IMAGE.CMD",
		"set_naokifile",
		"do not prefer a stack",
		"do not default to containers",
		"Host/package evidence",
		"Do not copy a canned skeleton",
		"BASE: <from evidence>",
		"Suggested TAG and IMAGE.NAME: shop-api",
	}
	for _, want := range mustContain {
		if !strings.Contains(got, want) {
			t.Fatalf("prompt missing %q\n---\n%s", want, got)
		}
	}

	forbidden := []string{
		"BASE: node:20-alpine",
		"RUN: npm ci",
		"RUN: npm run dev",
		"Example skeleton",
		"redis-server",
		"mariadbd",
		"mysqld",
		"postgres / initdb",
		"Never assume Redis",
		"MariaDB",
		"PostgreSQL",
	}
	for _, bad := range forbidden {
		if strings.Contains(got, bad) {
			t.Fatalf("prompt still encodes preference or engine name %q", bad)
		}
	}
}

func TestBuildSystemPrompt_KeepsVolatileDraft(t *testing.T) {
	got := BuildSystemPrompt("acme/shop-api", "main", "shop-api", []byte("COMPILER: \"1.0\"\n"), "workspace")
	if !strings.Contains(got, "Existing NAOKIFILE:") || !strings.Contains(got, "COMPILER: \"1.0\"") {
		t.Fatalf("volatile draft not embedded:\n%s", got)
	}
}

func TestBuildSystemPrompt_TeachesPreviewServing(t *testing.T) {
	got := BuildSystemPrompt("acme/shop-api", "main", "shop-api", nil, "workspace")
	for _, want := range []string{
		"PORTS:",
		"FIRST entry of IMAGE.PORTS",
		"$PORT",
		"all interfaces",
		"Placeholders",
		"no HTTP interface",
		"install curl",
		"${nki.service.<slug>.url}",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("prompt missing %q", want)
		}
	}
	if strings.Contains(got, "may be echo placeholders") {
		t.Fatal("prompt still allows echo placeholder RUN")
	}
	// Generalist, not specialist: no stack- or tool-specific recipes in code.
	for _, bad := range []string{"xvfb", "novnc", "ttyd", "Tkinter", "--host 0.0.0.0", "-b 0.0.0.0"} {
		if strings.Contains(got, bad) {
			t.Fatalf("prompt encodes a stack/tool recipe %q", bad)
		}
	}
}
