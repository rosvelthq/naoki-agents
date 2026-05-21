package config

type Config struct {
	Application ApplicationConfig
	GitHub      GitHubConfig
	Runtime     RuntimeConfig
	Jobs        JobsConfig
	Web         WebConfig
	Logging     LoggingConfig
	SMTP        SMTPConfig
	Secrets     SecretsConfig
	HostedVCS   HostedVCSConfig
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
	smtp, err := loadSMTP()
	if err != nil {
		return Config{}, err
	}
	return Config{
		Application: loadApplication(),
		GitHub:      gh,
		Runtime:     loadRuntime(),
		Jobs:        jobs,
		Web:         loadWeb(),
		Logging:     loadLogging(),
		SMTP:        smtp,
		Secrets:     loadSecrets(),
		HostedVCS:   loadHostedVCS(),
	}, nil
}
