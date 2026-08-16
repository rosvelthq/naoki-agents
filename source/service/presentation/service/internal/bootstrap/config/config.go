package config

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
	return Config{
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
	}, nil
}
