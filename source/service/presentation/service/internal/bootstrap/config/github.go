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
	pushQ, err := env.GetInt("EXTERNALS:GITHUB:PUSH_QUEUE_SIZE").PositiveDefault(64)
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
	appID, err := env.GetInt64("EXTERNALS:GITHUB:APP:ID").Int64Default(0)
	if err != nil {
		return GitHubAppConfig{}, err
	}
	return GitHubAppConfig{
		AppID:                     appID,
		Slug:                      env.GetString("EXTERNALS:GITHUB:APP:SLUG").Default(""),
		PrivateKeyPath:            env.GetString("EXTERNALS:GITHUB:PRIVATE_KEY_PATH").Default(""),
		WebhookSecret:             env.GetString("EXTERNALS:GITHUB:WEBHOOK_SECRET").Default(""),
		InstallStateSecret:        env.GetString("EXTERNALS:GITHUB:INSTALL_STATE_SECRET").Default(""),
		InstallSuccessRedirectURL: env.GetString("EXTERNALS:GITHUB:INSTALL_SUCCESS_REDIRECT_URL").Default(""),
	}, nil
}

func loadGitHubOAuth() GitHubOAuthConfig {
	return GitHubOAuthConfig{
		ClientID:     env.GetString("EXTERNALS:GITHUB:OAUTH:CLIENT_ID").Default(""),
		ClientSecret: env.GetString("EXTERNALS:GITHUB:OAUTH:CLIENT_SECRET").Default(""),
		RedirectURL:  env.GetString("EXTERNALS:GITHUB:OAUTH:REDIRECT_URL").Default(""),
		Scope:        env.GetString("EXTERNALS:GITHUB:OAUTH:SCOPE").Default("read:user"),
		StateSecret:  env.GetString("EXTERNALS:GITHUB:OAUTH:STATE_SECRET").Default(""),
	}
}
