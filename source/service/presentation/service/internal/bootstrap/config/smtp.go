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
	port, err := env.GetInt("EXTERNALS:SMTP:PORT").PositiveDefault(587)
	if err != nil {
		return SMTPConfig{}, err
	}
	user := env.GetString("EXTERNALS:SMTP:USER").Default("")
	return SMTPConfig{
		Host:               env.GetString("EXTERNALS:SMTP:HOST").Default(""),
		Port:               port,
		User:               user,
		Pass:               env.GetString("EXTERNALS:SMTP:PASSWORD").Default(""),
		OutboundNotifyFrom: env.GetString("INTERNAL:OUTBOUND:NOTIFY:FROM").Default(user),
		OutboundNotifyTo:   env.GetString("INTERNAL:OUTBOUND:NOTIFY:TO").Default(""),
	}, nil
}
