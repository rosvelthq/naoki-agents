package library_test

import (
	"testing"

	"naokiagents/service/core/application/services/integrations/supabase/library"
)

func TestTransformParentConfigAuthMirrorsOTPAndDropsSecrets(t *testing.T) {
	source := map[string]any{
		"mailer_otp_length":                   float64(6),
		"mailer_templates_magic_link_content": "<p>{{ .Token }}</p>",
		"site_url":                            "https://app.example",
		"uri_allow_list":                      "https://app.example/**",
		"external_email_enabled":              true,
		"smtp_pass":                           "secret",
		"external_github_secret":              "oauth-secret",
		"security_captcha_secret":             "captcha",
		"rate_limit_email_sent":               float64(30),
	}
	got := library.TransformParentConfig("auth", source)
	if got["mailer_otp_length"] != float64(6) {
		t.Fatalf("otp length = %#v", got["mailer_otp_length"])
	}
	if got["mailer_templates_magic_link_content"] != "<p>{{ .Token }}</p>" {
		t.Fatalf("template = %#v", got["mailer_templates_magic_link_content"])
	}
	if got["site_url"] != "https://app.example" {
		t.Fatalf("site_url = %#v", got["site_url"])
	}
	if _, ok := got["smtp_pass"]; ok {
		t.Fatal("copied smtp_pass")
	}
	if _, ok := got["external_github_secret"]; ok {
		t.Fatal("copied oauth secret")
	}
	if _, ok := got["security_captcha_secret"]; ok {
		t.Fatal("copied captcha secret")
	}
	if _, ok := got["rate_limit_email_sent"]; ok {
		t.Fatal("copied excluded rate limit")
	}
}

func TestTransformParentConfigStorageDropsCapabilities(t *testing.T) {
	got := library.TransformParentConfig("storage", map[string]any{
		"fileSizeLimit":    float64(50),
		"capabilities":     map[string]any{"list": true},
		"features":         map[string]any{"image": true},
		"migrationVersion": "1",
	})
	if got["fileSizeLimit"] != float64(50) {
		t.Fatalf("fileSizeLimit = %#v", got["fileSizeLimit"])
	}
	if _, ok := got["capabilities"]; ok {
		t.Fatal("kept capabilities")
	}
	if _, ok := got["features"]; ok {
		t.Fatal("kept features")
	}
}

func TestParentConfigSpecsCoverOfficialMirrorSet(t *testing.T) {
	if len(library.ParentConfigSpecs) != 6 {
		t.Fatalf("specs = %d, want 6", len(library.ParentConfigSpecs))
	}
}
