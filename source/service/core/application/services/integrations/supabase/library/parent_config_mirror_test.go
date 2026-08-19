package library_test

import (
	"testing"

	"naokiagents/service/core/application/services/integrations/supabase/library"
)

func TestTransformParentConfigAuthMirrorsOTPAndDropsTheRest(t *testing.T) {
	source := map[string]any{
		"mailer_otp_length":                   float64(8),
		"mailer_otp_exp":                      float64(3600),
		"mailer_templates_magic_link_content": "<p>{{ .Token }}</p>",
		"mailer_templates_magic_link_subject": "Your code",
		"external_email_enabled":              true,
		"site_url":                            "https://app.example",
		"uri_allow_list":                      "https://app.example/**",
		"smtp_pass":                           "secret",
		"external_github_secret":              "oauth-secret",
		"rate_limit_otp":                      float64(30),
	}
	got := library.TransformParentConfig("auth", source)
	if got["mailer_otp_length"] != float64(8) || got["mailer_otp_exp"] != float64(3600) {
		t.Fatalf("otp = %#v", got)
	}
	if got["mailer_templates_magic_link_content"] != "<p>{{ .Token }}</p>" {
		t.Fatalf("template = %#v", got["mailer_templates_magic_link_content"])
	}
	if got["external_email_enabled"] != true {
		t.Fatalf("email enabled = %#v", got["external_email_enabled"])
	}
	for _, banned := range []string{"site_url", "uri_allow_list", "smtp_pass", "external_github_secret", "rate_limit_otp"} {
		if _, ok := got[banned]; ok {
			t.Fatalf("copied %s", banned)
		}
	}
}

func TestTransformParentConfigIgnoresNonAuthDocuments(t *testing.T) {
	if got := library.TransformParentConfig("realtime", map[string]any{"enabled": true}); got != nil {
		t.Fatalf("realtime = %#v", got)
	}
	if got := library.TransformParentConfig("storage", map[string]any{"fileSizeLimit": float64(50)}); got != nil {
		t.Fatalf("storage = %#v", got)
	}
}

func TestParentConfigSpecsAreAuthOnly(t *testing.T) {
	if len(library.ParentConfigSpecs) != 1 || library.ParentConfigSpecs[0].Name != "auth" {
		t.Fatalf("specs = %#v", library.ParentConfigSpecs)
	}
}
