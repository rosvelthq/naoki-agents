package config

type Config struct {
	Application  ApplicationConfig
	GitHub       GitHubConfig
	Environments EnvironmentsConfig
	Jobs         JobsConfig
	Chat         ChatConfig
	Web          WebConfig
	Logging      LoggingConfig
	SMTP         SMTPConfig
	Secrets      SecretsConfig
	HostedVCS    HostedVCSConfig
	Storage      StorageConfig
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
	smtp, err := loadSMTP()
	if err != nil {
		return Config{}, err
	}
	storage, err := loadStorage()
	if err != nil {
		return Config{}, err
	}
	return Config{
		Application:  loadApplication(),
		GitHub:       gh,
		Environments: loadEnvironments(),
		Jobs:         jobs,
		Chat:         chat,
		Web:          loadWeb(),
		Logging:      loadLogging(),
		SMTP:         smtp,
		Secrets:      loadSecrets(),
		HostedVCS:    loadHostedVCS(),
		Storage:      storage,
	}, nil
}
