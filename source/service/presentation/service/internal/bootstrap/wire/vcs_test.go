package wire

import (
	"context"
	"strings"
	"testing"

	statesigner "naokiagents/service/adapters/installstatesigner/hmac"
	"naokiagents/service/core/domain/vcs"
	"naokiagents/service/presentation/service/internal/bootstrap/config"
	"naokiagents/service/presentation/service/internal/bootstrap/dependencies"
)

func TestWireVCS_WebhooksWithoutInstall(t *testing.T) {
	deps := &dependencies.Dependencies{}
	s := &state{}

	cfg := config.Config{
		GitHub: config.GitHubConfig{
			App: config.GitHubAppConfig{
				WebhookSecret: "whsec-test",
			},
			PushQueueSize: 4,
		},
	}

	if err := WireVCS(cfg, deps, s); err != nil {
		t.Fatalf("WireVCS: %v", err)
	}
	if deps.Infra.VCSWebhookSecret != "whsec-test" {
		t.Fatalf("webhook secret = %q", deps.Infra.VCSWebhookSecret)
	}
	if deps.UseCases.VCSPushWebhook == nil {
		t.Fatal("expected push webhook handler")
	}
	if deps.UseCases.StartVCSInstall != nil {
		t.Fatal("install flow should stay unwired without app slug/secret")
	}
}

func TestWireVCS_RequiresInstallSecretWhenSlugSet(t *testing.T) {
	deps := &dependencies.Dependencies{}
	s := &state{vcsAppClient: stubVCSAppClient{}}

	cfg := config.Config{
		GitHub: config.GitHubConfig{
			App: config.GitHubAppConfig{
				Slug:          "naoki",
				WebhookSecret: "whsec-test",
			},
			PushQueueSize: 4,
		},
	}

	err := WireVCS(cfg, deps, s)
	if err == nil {
		t.Fatal("expected missing install state secret error")
	}
	if !strings.Contains(err.Error(), "GITHUB_INSTALL_STATE_SECRET") {
		t.Fatalf("error = %v", err)
	}
	if deps.UseCases.VCSPushWebhook == nil {
		t.Fatal("expected webhooks to be wired before install validation fails")
	}
}

func TestWireVCS_WiresInstallWhenSecretPresent(t *testing.T) {
	deps := &dependencies.Dependencies{}
	s := &state{vcsAppClient: stubVCSAppClient{}}

	cfg := config.Config{
		GitHub: config.GitHubConfig{
			App: config.GitHubAppConfig{
				Slug:               "naoki",
				InstallStateSecret: "install-hmac-secret",
			},
			PushQueueSize: 4,
		},
	}

	if err := WireVCS(cfg, deps, s); err != nil {
		t.Fatalf("WireVCS: %v", err)
	}
	if deps.UseCases.StartVCSInstall == nil || deps.UseCases.CompleteVCSInstall == nil {
		t.Fatal("expected install use cases")
	}
}

func TestWireVCS_WiresOAuthWhenConfigured(t *testing.T) {
	deps := &dependencies.Dependencies{}
	s := &state{}

	cfg := config.Config{
		GitHub: config.GitHubConfig{
			OAuth: config.GitHubOAuthConfig{
				ClientID:     "cid",
				ClientSecret: "csec",
				RedirectURL:  "http://localhost/callback",
				StateSecret:  "oauth-hmac-secret",
				Scope:        "read:user",
			},
			PushQueueSize: 4,
		},
	}

	if err := WireVCS(cfg, deps, s); err != nil {
		t.Fatalf("WireVCS: %v", err)
	}
	if deps.UseCases.StartVCSOAuth == nil || deps.UseCases.CompleteVCSOAuth == nil {
		t.Fatal("expected oauth use cases")
	}
	if deps.Infra.VCSOAuthRedirectURL != cfg.GitHub.OAuth.RedirectURL {
		t.Fatalf("redirect = %q", deps.Infra.VCSOAuthRedirectURL)
	}
}

func TestWireVCS_OAuthPartialConfigFails(t *testing.T) {
	deps := &dependencies.Dependencies{}
	s := &state{}

	cfg := config.Config{
		GitHub: config.GitHubConfig{
			App: config.GitHubAppConfig{WebhookSecret: "whsec"},
			OAuth: config.GitHubOAuthConfig{
				ClientID: "cid",
			},
			PushQueueSize: 4,
		},
	}

	err := WireVCS(cfg, deps, s)
	if err == nil {
		t.Fatal("expected partial oauth config error")
	}
	if !strings.Contains(err.Error(), "EXTERNALS__GITHUB__OAUTH") {
		t.Fatalf("error = %v", err)
	}
	if deps.UseCases.VCSPushWebhook == nil {
		t.Fatal("expected webhooks wired before oauth validation")
	}
}

func TestWireVCS_WebhookHandlersDistinct(t *testing.T) {
	deps := &dependencies.Dependencies{}
	s := &state{}

	cfg := config.Config{
		GitHub: config.GitHubConfig{
			App:           config.GitHubAppConfig{WebhookSecret: "whsec"},
			PushQueueSize: 2,
		},
	}

	if err := WireVCS(cfg, deps, s); err != nil {
		t.Fatal(err)
	}
	if deps.UseCases.VCSInstallationWebhook == nil {
		t.Fatal("missing installation webhook")
	}
	if deps.UseCases.VCSPullRequestWebhook == nil {
		t.Fatal("missing PR webhook")
	}
}

func TestWireVCS_InstallSignerRejectsEmptySecret(t *testing.T) {
	if _, err := statesigner.New(nil); err == nil {
		t.Fatal("expected empty install secret to fail signer init")
	}
}

type stubVCSAppClient struct{}

func (stubVCSAppClient) GetInstallation(context.Context, string) (*vcs.Installation, error) {
	return nil, nil
}
