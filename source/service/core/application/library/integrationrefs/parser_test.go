package integrationrefs_test

import (
	"testing"

	"naokiagents/service/core/application/library/integrationrefs"
	"naokiagents/service/core/domain/naokifile"
)

func TestFlatten(t *testing.T) {
	tests := map[string]string{
		"$int.backend.url":                                      "$INT__BACKEND__URL",
		"${int.backend.publishable-key}":                        "${INT__BACKEND__PUBLISHABLE_KEY}",
		"${int.analytics.database-url:-postgresql://localhost}": "${INT__ANALYTICS__DATABASE_URL:-postgresql://localhost}",
		"x=${int.backend.url}; y=$int.analytics.jwks-url":       "x=${INT__BACKEND__URL}; y=$INT__ANALYTICS__JWKS_URL",
	}
	for input, want := range tests {
		got, err := integrationrefs.Flatten(input)
		if err != nil {
			t.Fatalf("Flatten(%q): %v", input, err)
		}
		if got != want {
			t.Fatalf("Flatten(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestInterpolateScriptKeepsCanonicalReferencesForTheShell(t *testing.T) {
	got, gaps, err := integrationrefs.InterpolateScript(
		"echo ${APP_ENV} ${int.backend.secret-key:-local}",
		[]map[string]string{{"APP_ENV": "dev", "INT__BACKEND__SECRET_KEY": "must-not-leak"}},
	)
	if err != nil {
		t.Fatal(err)
	}
	if len(gaps) != 0 {
		t.Fatalf("gaps=%v", gaps)
	}
	if want := "echo dev ${INT__BACKEND__SECRET_KEY:-local}"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestRuntimeTemplatesWalksNestedWorkflowScripts(t *testing.T) {
	n := naokifile.Naokifile{Workflows: naokifile.Workflows{Scripts: map[string]naokifile.Script{
		"SETUP": {{Kind: naokifile.ActionStep, Actions: []naokifile.Action{
			{Kind: naokifile.ActionSet, Set: "URL=${int.backend.url}"},
			{Kind: naokifile.ActionRun, Run: "echo $int.backend.url"},
		}}},
	}}}
	got := integrationrefs.RuntimeTemplates(n)
	if len(got) != 2 {
		t.Fatalf("templates=%v", got)
	}
}

func TestParseTemplateRejectsMalformedReference(t *testing.T) {
	if _, err := integrationrefs.ParseTemplate("${int.Backend.url}"); err == nil {
		t.Fatal("expected malformed reference error")
	}
}
