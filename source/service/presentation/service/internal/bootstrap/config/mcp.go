package config

import "naokiagents/service/presentation/service/internal/bootstrap/env"

// MCPConfig gates the MCP feature. Enabled is the global kill-switch
// (default true); AllowPrivate is the dev escape hatch that lets the client
// dial private/loopback addresses (default false). OAuthStateSecret enables
// the OAuth flow (empty ⇒ OAuth disabled, static/header servers still work);
// CallbackRedirectURL is the workbench page the public callback bounces to.
//
// GoogleOAuthClientID/Secret are the pre-registered OAuth client for
// accounts.google.com (Drive MCP and other Google remote MCPs that lack DCR).
type MCPConfig struct {
	Enabled                 bool
	AllowPrivate            bool
	OAuthStateSecret        string
	CallbackRedirectURL     string
	GoogleOAuthClientID     string
	GoogleOAuthClientSecret string
}

func loadMCP() MCPConfig {
	return MCPConfig{
		Enabled:                 env.GetBool("EXTERNALS:MCP:ENABLED").Default(true),
		AllowPrivate:            env.GetBool("EXTERNALS:MCP:ALLOW_PRIVATE").Default(false),
		OAuthStateSecret:        env.GetString("EXTERNALS:MCP:OAUTH:STATE_SECRET").Default(""),
		CallbackRedirectURL:     env.GetString("EXTERNALS:MCP:OAUTH:CALLBACK_REDIRECT_URL").Default(""),
		GoogleOAuthClientID:     env.GetString("EXTERNALS:MCP:OAUTH:GOOGLE:CLIENT_ID").Default(""),
		GoogleOAuthClientSecret: env.GetString("EXTERNALS:MCP:OAUTH:GOOGLE:CLIENT_SECRET").Default(""),
	}
}
