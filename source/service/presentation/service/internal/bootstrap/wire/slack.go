package wire

import (
	"fmt"
	"strings"

	statesigner "naokiagents/service/adapters/installstatesigner/hmac"
	slackprovider "naokiagents/service/adapters/slackprovider/slack"
	slackdisconnect "naokiagents/service/core/application/usecases/slack/disconnect"
	completeslack "naokiagents/service/core/application/usecases/slack/oauth/complete"
	startslack "naokiagents/service/core/application/usecases/slack/oauth/start"
	slackstatus "naokiagents/service/core/application/usecases/slack/status"
	"naokiagents/service/presentation/service/internal/bootstrap/config"
	"naokiagents/service/presentation/service/internal/bootstrap/dependencies"
)

// WireSlack builds the Slack OAuth (incoming-webhook) use cases. Slack is
// optional: when no OAuth credentials are configured, the connect endpoints stay
// unregistered and the outbound Slack channel simply has nothing to deliver to.
func WireSlack(cfg config.Config, d *dependencies.Dependencies) error {
	// Status/disconnect only need the repository. Building them unconditionally
	// keeps them ready; their routes are still gated on the connect flow being
	// enabled (SlackEnabled), so they are unreachable until OAuth is configured.
	if d.Repos.SlackIntegration != nil {
		d.UseCases.SlackStatus = slackstatus.NewUseCase(d.Repos.SlackIntegration)
		d.UseCases.SlackDisconnect = slackdisconnect.NewUseCase(d.Repos.SlackIntegration)
	}

	clientID := strings.TrimSpace(cfg.Slack.ClientID)
	clientSecret := strings.TrimSpace(cfg.Slack.ClientSecret)
	redirect := strings.TrimSpace(cfg.Slack.RedirectURL)
	stateSecret := strings.TrimSpace(cfg.Slack.StateSecret)

	if clientID == "" && clientSecret == "" && redirect == "" && stateSecret == "" {
		return nil // Slack OAuth not configured — connect flow disabled.
	}
	if clientID == "" || clientSecret == "" || redirect == "" || stateSecret == "" {
		return fmt.Errorf("Slack OAuth requires EXTERNALS__SLACK__OAUTH__CLIENT_ID, CLIENT_SECRET, REDIRECT_URL, and STATE_SECRET")
	}

	signer, err := statesigner.NewOAuth([]byte(stateSecret))
	if err != nil {
		return fmt.Errorf("init slack oauth state signer: %w", err)
	}
	client, err := slackprovider.NewOAuthClient(slackprovider.OAuthConfig{
		ClientID:     clientID,
		ClientSecret: clientSecret,
		RedirectURL:  redirect,
	}, nil)
	if err != nil {
		return fmt.Errorf("init slack oauth client: %w", err)
	}

	d.UseCases.StartSlackOAuth = startslack.NewUseCase(client, signer)
	d.UseCases.CompleteSlackOAuth = completeslack.NewUseCase(signer, client, d.Repos.SlackIntegration)
	return nil
}
