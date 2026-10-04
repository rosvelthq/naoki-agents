package bootstrap_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	completeinstall "naokiagents/service/core/application/usecases/vcs/capabilities/installations/complete"
	startinstall "naokiagents/service/core/application/usecases/vcs/capabilities/installations/start"
	completeoauth "naokiagents/service/core/application/usecases/vcs/capabilities/oauth/complete"
	startoauth "naokiagents/service/core/application/usecases/vcs/capabilities/oauth/start"
	installationwebhook "naokiagents/service/core/application/usecases/vcs/capabilities/webhooks/installation"
	mergerequestwebhook "naokiagents/service/core/application/usecases/vcs/capabilities/webhooks/mergerequest"
	pushwebhook "naokiagents/service/core/application/usecases/vcs/capabilities/webhooks/push"
	"naokiagents/service/presentation/service/internal/bootstrap"
	"naokiagents/service/presentation/service/internal/bootstrap/composition"
	"naokiagents/service/presentation/service/internal/bootstrap/config"
	"naokiagents/service/presentation/service/internal/bootstrap/dependencies"
	conversationspg "naokiagents/services/conversations/postgres"
)

func TestConfigureHTTPMux_CoreRoutesRegistered(t *testing.T) {
	deps := minimalDepsForMux()
	mux := http.NewServeMux()
	bootstrap.ConfigureHTTPMux(mux, deps)

	routes := []struct {
		method, path string
	}{
		{http.MethodGet, "/healthz"},
		{http.MethodPost, "/v1/auth/otp"},
		{http.MethodPost, "/v1/auth/otp/verify"},
		{http.MethodPost, "/v1/webhooks/github"},
		{http.MethodPost, "/v1/integrations/github/install/start"},
		{http.MethodPost, "/v1/integrations/github/oauth/start"},
		{http.MethodGet, "/v1/integrations/github/oauth/callback"},
		{http.MethodPost, "/v1/organizations"},
		{http.MethodGet, "/v1/projects"},
	}
	for _, r := range routes {
		req := httptest.NewRequest(r.method, r.path, nil)
		if r.path == "/v1/projects" {
			req.SetPathValue("projectId", "p-1")
		}
		_, pattern := mux.Handler(req)
		if pattern == "" {
			t.Errorf("route not registered: %s %s", r.method, r.path)
		}
	}
}

func TestConfigureHTTPMux_BillingRoutesWhenEnabled(t *testing.T) {
	deps := minimalDepsForMux()
	deps.Config.Billing.Enabled = true
	deps.Config.Billing.StripeWebhookSecret = "whsec_test"
	mux := http.NewServeMux()
	bootstrap.ConfigureHTTPMux(mux, deps)

	for _, r := range []struct{ method, path string }{
		{http.MethodGet, "/v1/billing/plans"},
		{http.MethodPost, "/v1/billing/checkout"},
		{http.MethodPost, "/v1/billing/portal"},
		{http.MethodPost, "/v1/webhooks/stripe"},
	} {
		req := httptest.NewRequest(r.method, r.path, nil)
		_, pattern := mux.Handler(req)
		if pattern == "" {
			t.Errorf("route not registered: %s %s", r.method, r.path)
		}
	}
}

func TestConfigureHTTPMux_SkipsBillingWhenDisabled(t *testing.T) {
	mux := http.NewServeMux()
	bootstrap.ConfigureHTTPMux(mux, minimalDepsForMux())

	req := httptest.NewRequest(http.MethodPost, "/v1/webhooks/stripe", nil)
	_, pattern := mux.Handler(req)
	if pattern == "POST /v1/webhooks/stripe" {
		t.Fatal("expected stripe webhook route to be absent")
	}
}

func TestConfigureHTTPMux_SkipsWebhooksWithoutSecret(t *testing.T) {
	deps := minimalDepsForMux()
	deps.Infra.VCSWebhookSecret = ""

	mux := http.NewServeMux()
	bootstrap.ConfigureHTTPMux(mux, deps)

	req := httptest.NewRequest(http.MethodPost, "/v1/webhooks/github", nil)
	_, pattern := mux.Handler(req)
	if pattern == "POST /v1/webhooks/github" {
		t.Fatal("expected dedicated webhook route to be absent")
	}
}

func TestConfigureHTTPMux_WiresWebhooksWhenSecretSet(t *testing.T) {
	mux := http.NewServeMux()
	bootstrap.ConfigureHTTPMux(mux, minimalDepsForMux())

	req := httptest.NewRequest(http.MethodPost, "/v1/webhooks/github", nil)
	_, pattern := mux.Handler(req)
	if pattern != "POST /v1/webhooks/github" {
		t.Fatalf("pattern = %q", pattern)
	}
}

func TestConfigureHTTPMux_PasswordAuthRoutesWhenEnabled(t *testing.T) {
	t.Setenv("INTERNAL__AUTH__SIGNUP_ENABLED", "true")
	t.Setenv("INTERNAL__AUTH__PASSWORD_LOGIN_ENABLED", "true")

	deps := minimalDepsForMux()
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	deps.Config = cfg

	mux := http.NewServeMux()
	bootstrap.ConfigureHTTPMux(mux, deps)

	for _, r := range []struct{ method, path string }{
		{http.MethodPost, "/v1/auth/signup"},
		{http.MethodPost, "/v1/auth/login"},
	} {
		req := httptest.NewRequest(r.method, r.path, nil)
		_, pattern := mux.Handler(req)
		if pattern == "" {
			t.Errorf("route not registered: %s %s", r.method, r.path)
		}
	}
}

// /v2 is mounted when the conversations service is wired, and not otherwise.
func TestConfigureHTTPMux_V2ThreadRoutes(t *testing.T) {
	v2 := []string{"/v2/threads/0190a000-0000-7000-8000-000000000001", "/v2/threads/0190a000-0000-7000-8000-000000000001/messages"}

	deps := minimalDepsForMux()
	deps.Infra.Conversations = conversationspg.New(nil)
	mux := http.NewServeMux()
	bootstrap.ConfigureHTTPMux(mux, deps)
	for _, path := range v2 {
		if _, pattern := mux.Handler(httptest.NewRequest(http.MethodGet, path, nil)); pattern != "/v2/" {
			t.Errorf("GET %s: pattern %q, want /v2/", path, pattern)
		}
	}

	mux = http.NewServeMux()
	bootstrap.ConfigureHTTPMux(mux, minimalDepsForMux())
	for _, path := range v2 {
		if _, pattern := mux.Handler(httptest.NewRequest(http.MethodGet, path, nil)); pattern != "" {
			t.Errorf("GET %s: pattern %q without conversations, want none", path, pattern)
		}
	}
}

func minimalDepsForMux() *dependencies.Dependencies {
	return &dependencies.Dependencies{
		Infra: dependencies.InfraDeps{
			VCSWebhookSecret:             "whsec-test",
			VCSInstallSuccessRedirectURL: "http://localhost/installed",
			VCSOAuthRedirectURL:          "http://localhost/oauth",
		},
		UseCases: dependencies.UseCaseDeps{
			StartVCSInstall:        &startinstall.UseCase{},
			CompleteVCSInstall:     &completeinstall.UseCase{},
			StartVCSOAuth:          &startoauth.UseCase{},
			CompleteVCSOAuth:       &completeoauth.UseCase{},
			VCSInstallationWebhook: &installationwebhook.UseCase{},
			VCSPullRequestWebhook:  &mergerequestwebhook.UseCase{},
			VCSPushWebhook:         &pushwebhook.UseCase{},
		},
		Services: dependencies.ServiceDeps{},
		App:      composition.NewApp(),
	}
}
