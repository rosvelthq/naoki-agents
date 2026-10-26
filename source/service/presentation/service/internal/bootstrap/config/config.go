package config

import (
	"fmt"

	"naokiagents/service/presentation/service/internal/bootstrap/env"
)

type Config struct {
	Application          ApplicationConfig
	Auth                 AuthConfig
	GitHub               GitHubConfig
	Environments         EnvironmentsConfig
	Jobs                 JobsConfig
	Chat                 ChatConfig
	Sessions             SessionsConfig
	Agentic              AgenticConfig
	Web                  WebConfig
	Logging              LoggingConfig
	SMTP                 SMTPConfig
	Secrets              SecretsConfig
	HostedVCS            HostedVCSConfig
	MCP                  MCPConfig
	Slack                SlackConfig
	SupabaseIntegrations SupabaseIntegrationsConfig
	Billing              BillingConfig
	Appvars              AppvarsConfig
}

// LoadBoot reads only the database locator needed to fetch the appvars
// revision. Full validation happens in Load after that revision is published.
func LoadBoot() Config {
	return Config{
		Application: ApplicationConfig{
			DatabaseURL: env.GetString("INTERNAL:DATABASE_URLS:PRIMARY").Default("postgresql://postgres:postgres@127.0.0.1:11022/postgres"),
		},
		Appvars: loadAppvars(),
	}
}

func Load() (Config, error) {
	gh, err := loadGitHub()
	if err != nil {
		return Config{}, err
	}
	jobs, err := loadJobs()
	if err != nil {
		return Config{}, err
	}
	chat, err := loadChat()
	if err != nil {
		return Config{}, err
	}
	sessions, err := loadSessions()
	if err != nil {
		return Config{}, err
	}
	agentic, err := loadAgentic()
	if err != nil {
		return Config{}, err
	}
	smtp, err := loadSMTP()
	if err != nil {
		return Config{}, err
	}
	app, err := loadApplication()
	if err != nil {
		return Config{}, err
	}
	environments, err := loadEnvironments()
	if err != nil {
		return Config{}, err
	}
	billing, err := loadBilling()
	if err != nil {
		return Config{}, err
	}
	cfg := Config{
		Application:          app,
		Auth:                 loadAuth(),
		GitHub:               gh,
		Environments:         environments,
		Jobs:                 jobs,
		Chat:                 chat,
		Sessions:             sessions,
		Agentic:              agentic,
		Web:                  loadWeb(),
		Logging:              loadLogging(),
		SMTP:                 smtp,
		Secrets:              loadSecrets(),
		HostedVCS:            loadHostedVCS(),
		MCP:                  loadMCP(),
		Slack:                loadSlack(),
		SupabaseIntegrations: loadSupabaseIntegrations(),
		Billing:              billing,
		Appvars:              loadAppvars(),
	}
	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

// Validate rejects enabled feature families whose required graph roots cannot
// be registered. Keep these checks with configuration loading so deployment
// fails before bootstrap reaches a deferred DI resolution.
func (c Config) Validate() error {
	if c.Chat.Enabled && !c.Sessions.Enabled {
		return fmt.Errorf("INTERNAL:CHAT:ENABLED requires INTERNAL:SESSIONS:ENABLED")
	}
	if c.Agentic.Enabled && !c.Sessions.Enabled {
		return fmt.Errorf("INTERNAL:AGENTIC:ENABLED requires INTERNAL:SESSIONS:ENABLED")
	}
	if c.Environments.ProviderMode != "" && (c.GitHub.App.AppID == 0 || len(c.GitHub.App.PrivateKey) == 0) {
		return fmt.Errorf("INTERNAL:POD:DRIVER (or INTERNAL:ENVIRONMENT:PROVIDER) requires EXTERNALS:GITHUB:APP:ID and EXTERNALS:GITHUB:PRIVATE_KEY")
	}
	return nil
}
