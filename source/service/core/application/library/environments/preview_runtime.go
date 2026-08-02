package environments

import (
	"strings"
)

// PreviewRuntimeInput is the public routing identity for one published entry service.
type PreviewRuntimeInput struct {
	RouteID           string // endpoint UUID → public hostname
	EnvironmentDomain string
	PublicBaseURL     string
}

// ApplyPreviewRuntimeEnv injects the browser-facing app URL and dev bind settings
// so workloads behave as if deployed on the public environment host (ngrok-style).
// It only sets environment variables — it never mutates the repo's tracked files.
func ApplyPreviewRuntimeEnv(env map[string]string, in PreviewRuntimeInput) {
	if env == nil || strings.TrimSpace(in.RouteID) == "" {
		return
	}
	appURL := PublicURL(in.RouteID, in.EnvironmentDomain, in.PublicBaseURL)
	env["NAOKI_APP_URL"] = appURL
	env["APP_URL"] = appURL
	env["NEXT_PUBLIC_APP_URL"] = appURL
	env["NEXTAUTH_URL"] = appURL
	env["HOSTNAME"] = "0.0.0.0"
	env["HOST"] = "0.0.0.0"
}
