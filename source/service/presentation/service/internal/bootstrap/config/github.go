package config

import "naokiagents/service/presentation/service/internal/bootstrap/env"

type GitHubConfig struct {
	App           GitHubAppConfig
	OAuth         GitHubOAuthConfig
	PushQueueSize int
}

type GitHubAppConfig struct {
	AppID                     int64
	Slug                      string
	PrivateKeyPath            string
	WebhookSecret             string
	InstallStateSecret        string
	InstallSuccessRedirectURL string
}

type GitHubOAuthConfig struct {
	ClientID     string
	ClientSecret string
	RedirectURL  string
	Scope        string
	StateSecret  string
}

func loadGitHub() (GitHubConfig, error) {
	pushQ, err := env.GetInt("NAOKI_GITHUB_PUSH_QUEUE_SIZE").PositiveDefault(64)
	if err != nil {
		return GitHubConfig{}, err
	}
	app, err := loadGitHubApp()
	if err != nil {
		return GitHubConfig{}, err
	}
	return GitHubConfig{
		App:           app,
		OAuth:         loadGitHubOAuth(),
		PushQueueSize: pushQ,
	}, nil
}

func loadGitHubApp() (GitHubAppConfig, error) {
	appID, err := env.GetInt64("GITHUB_APP_ID").Int64Default(0)
	if err != nil {
		return GitHubAppConfig{}, err
	}
	return GitHubAppConfig{
		AppID:                     appID,
		Slug:                      env.GetString("GITHUB_APP_SLUG").Default(""),
		PrivateKeyPath:            env.GetString("GITHUB_PRIVATE_KEY_PATH").Default(""),
		WebhookSecret:             env.GetString("GITHUB_WEBHOOK_SECRET").Default(""),
		InstallStateSecret:        env.GetString("GITHUB_INSTALL_STATE_SECRET").Default(""),
		InstallSuccessRedirectURL: env.GetString("GITHUB_INSTALL_SUCCESS_REDIRECT_URL").Default(""),
	}, nil
}

func loadGitHubOAuth() GitHubOAuthConfig {
	return GitHubOAuthConfig{
		ClientID:     env.GetString("GITHUB_OAUTH_CLIENT_ID").Default(""),
		ClientSecret: env.GetString("GITHUB_OAUTH_CLIENT_SECRET").Default(""),
		RedirectURL:  env.GetString("GITHUB_OAUTH_REDIRECT_URL").Default(""),
		Scope:        env.GetString("GITHUB_OAUTH_SCOPE").Default("read:user"),
		StateSecret:  env.GetString("GITHUB_OAUTH_STATE_SECRET").Default(""),
	}
}
