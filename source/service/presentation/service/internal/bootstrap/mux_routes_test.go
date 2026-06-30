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
	"naokiagents/service/presentation/service/internal/bootstrap/dependencies"
)

func TestConfigureHTTPMux_CoreRoutesRegistered(t *testing.T) {
	deps := minimalDepsForMux()
	mux := http.NewServeMux()
	bootstrap.ConfigureHTTPMux(mux, deps)

	routes := []struct {
		method, path string
	}{
		{http.MethodGet, "/healthz"},
		{http.MethodPost, "/v1/auth/login"},
		{http.MethodPost, "/v1/auth/signup"},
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
