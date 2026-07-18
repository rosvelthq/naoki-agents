package config

import (
	"fmt"

	"naokiagents/service/presentation/service/internal/bootstrap/env"
)

type GitHubConfig struct {
	App           GitHubAppConfig
	OAuth         GitHubOAuthConfig
	PushQueueSize int
}

type GitHubAppConfig struct {
	AppID                     int64
	Slug                      string
	PrivateKey                []byte // PEM via EXTERNALS__GITHUB__PRIVATE_KEY (inline or file:)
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
	key, err := env.GetBytes("EXTERNALS:GITHUB:PRIVATE_KEY").BytesDefault(nil)
	if err != nil {
		return GitHubAppConfig{}, err
	}
	// Legacy bare path. Prefer EXTERNALS__GITHUB__PRIVATE_KEY=file:/path/to.pem.
	if len(key) == 0 {
		if path := env.GetString("EXTERNALS:GITHUB:PRIVATE_KEY_PATH").Default(""); path != "" {
			b, err := env.ReadFileBytes(path)
			if err != nil {
				return GitHubAppConfig{}, fmt.Errorf("EXTERNALS__GITHUB__PRIVATE_KEY_PATH: %w", err)
			}
			key = b
		}
	}
	return GitHubAppConfig{
		AppID:                     appID,
		Slug:                      env.GetString("EXTERNALS:GITHUB:APP:SLUG").Default(""),
		PrivateKey:                []byte(key),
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
