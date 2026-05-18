package config

import "naokiagents/service/presentation/service/internal/bootstrap/env"

type SMTPConfig struct {
	Host string
	Port int
	User string
	Pass string
}

func loadSMTP() (SMTPConfig, error) {
	port, err := env.GetInt("SMTP_PORT").PositiveDefault(587)
	if err != nil {
		return SMTPConfig{}, err
	}
	return SMTPConfig{
		Host: env.GetString("SMTP_HOST").Default(""),
		Port: port,
		User: env.GetString("SMTP_USER").Default(""),
		Pass: env.GetString("SMTP_PASSWORD").Default(""),
	}, nil
}
