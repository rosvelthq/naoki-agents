package bootstrap_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	completeinstall "naokiagents/service/core/application/usecases/vcs/capabilities/installations/complete"
	startinstall "naokiagents/service/core/application/usecases/vcs/capabilities/installations/start"
	completeoauth "naokiagents/service/core/application/usecases/vcs/capabilities/oauth/complete"
	startoauth "naokiagents/service/core/application/usecases/vcs/capabilities/oauth/start"
	"naokiagents/service/presentation/service/internal/bootstrap"
	"naokiagents/service/presentation/service/internal/bootstrap/composition"
	"naokiagents/service/presentation/service/internal/bootstrap/dependencies"
)

func TestConfigureHTTPMux_OAuthRoutesRegistered(t *testing.T) {
	deps := minimalDepsForMuxTest()
	mux := http.NewServeMux()
	bootstrap.ConfigureHTTPMux(mux, deps)

	req := httptest.NewRequest(http.MethodPost, "/v1/integrations/github/oauth/start", nil)
	_, pattern := mux.Handler(req)
	if pattern == "" {
		t.Fatal("expected oauth start route to be registered")
	}
}

func minimalDepsForMuxTest() *dependencies.Dependencies {
	return &dependencies.Dependencies{
		Infra: dependencies.InfraDeps{
			VCSWebhookSecret:             "whsec",
			VCSInstallSuccessRedirectURL: "http://localhost/installed",
			VCSOAuthRedirectURL:          "http://localhost/oauth",
		},
		UseCases: dependencies.UseCaseDeps{
			StartVCSInstall:    &startinstall.UseCase{},
			CompleteVCSInstall: &completeinstall.UseCase{},
			StartVCSOAuth:      &startoauth.UseCase{},
			CompleteVCSOAuth:   &completeoauth.UseCase{},
		},
		Services: dependencies.ServiceDeps{},
		App:      composition.NewApp(),
	}
}
