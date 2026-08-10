package config

import (
	"strings"

	"naokiagents/service/presentation/service/internal/bootstrap/env"
)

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
	// Relays authenticate with a username, not an address (Resend uses the
	// literal "resend"), so only fall back to it when it is one.
	fromFallback := ""
	if strings.Contains(user, "@") {
		fromFallback = user
	}
	return SMTPConfig{
		Host:               env.GetString("EXTERNALS:SMTP:HOST").Default(""),
		Port:               port,
		User:               user,
		Pass:               env.GetString("EXTERNALS:SMTP:PASSWORD").Default(""),
		OutboundNotifyFrom: env.GetString("INTERNAL:OUTBOUND:NOTIFY:FROM").Default(fromFallback),
		OutboundNotifyTo:   env.GetString("INTERNAL:OUTBOUND:NOTIFY:TO").Default(""),
	}, nil
}
