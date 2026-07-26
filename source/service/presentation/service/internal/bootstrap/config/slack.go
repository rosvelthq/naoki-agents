package config

import "naokiagents/service/presentation/service/internal/bootstrap/env"

// SlackConfig holds the Slack OAuth (incoming-webhook) credentials. All values
// default to empty; when any is set, WireSlack requires the full set. Slack is
// optional — an empty config leaves the endpoints unregistered.
//
// CallbackRedirectURL is the frontend page Slack's public redirect bounces to
// (it POSTs code+state back to the API with the caller's bearer).
type SlackConfig struct {
	ClientID            string
	ClientSecret        string
	RedirectURL         string
	StateSecret         string
	CallbackRedirectURL string
}

func loadSlack() SlackConfig {
	return SlackConfig{
		ClientID:            env.GetString("EXTERNALS:SLACK:OAUTH:CLIENT_ID").Default(""),
		ClientSecret:        env.GetString("EXTERNALS:SLACK:OAUTH:CLIENT_SECRET").Default(""),
		RedirectURL:         env.GetString("EXTERNALS:SLACK:OAUTH:REDIRECT_URL").Default(""),
		StateSecret:         env.GetString("EXTERNALS:SLACK:OAUTH:STATE_SECRET").Default(""),
		CallbackRedirectURL: env.GetString("EXTERNALS:SLACK:OAUTH:CALLBACK_REDIRECT_URL").Default(""),
	}
}
