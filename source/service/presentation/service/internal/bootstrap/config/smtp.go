package config

import "naokiagents/service/presentation/service/internal/bootstrap/env"

type SMTPConfig struct {
	Host               string
	Port               int
	User               string
	Pass               string
	OutboundNotifyFrom string
	OutboundNotifyTo   string
}

func loadSMTP() (SMTPConfig, error) {
	port, err := env.GetInt("SMTP_PORT").PositiveDefault(587)
	if err != nil {
		return SMTPConfig{}, err
	}
	user := env.GetString("SMTP_USER").Default("")
	return SMTPConfig{
		Host:               env.GetString("SMTP_HOST").Default(""),
		Port:               port,
		User:               user,
		Pass:               env.GetString("SMTP_PASSWORD").Default(""),
		OutboundNotifyFrom: env.GetString("NAOKI_OUTBOUND_NOTIFY_FROM").Default(user),
		OutboundNotifyTo:   env.GetString("NAOKI_OUTBOUND_NOTIFY_TO").Default(""),
	}, nil
}
