package environments

import (
	"context"
	"strings"

	"naokiagents/service/core/ports/output"
)

// PreviewRuntimeInput is the public routing identity for one published entry port.
type PreviewRuntimeInput struct {
	EnvironmentID     string
	HostPort          int
	EnvironmentDomain string
	PublicBaseURL     string
}

// ApplyPreviewRuntimeEnv injects the browser-facing app URL and dev bind settings
// so workloads behave as if deployed on the public environment host (ngrok-style).
func ApplyPreviewRuntimeEnv(env map[string]string, in PreviewRuntimeInput) {
	if env == nil || in.HostPort <= 0 || strings.TrimSpace(in.EnvironmentID) == "" {
		return
	}
	appURL := PublicURL(in.HostPort, in.EnvironmentID, in.EnvironmentDomain, in.PublicBaseURL)
	env["NAOKI_APP_URL"] = appURL
	env["APP_URL"] = appURL
	env["NEXT_PUBLIC_APP_URL"] = appURL
	env["NEXTAUTH_URL"] = appURL
	env["HOSTNAME"] = "0.0.0.0"
	env["HOST"] = "0.0.0.0"
}

// ConfigureNextPreviewRuntime patches next.config and dev bind for Next.js previews.
func ConfigureNextPreviewRuntime(
	ctx context.Context,
	runEnv output.Environment,
	workingDir string,
	in PreviewRuntimeInput,
) error {
	devHostname := PublicDevOriginHostname(in.HostPort, in.EnvironmentID, in.EnvironmentDomain)
	devHostPort := PublicDevOriginHost(in.HostPort, in.EnvironmentID, in.EnvironmentDomain, in.PublicBaseURL)
	if err := PatchNextPreviewDevOrigins(ctx, runEnv, workingDir, devHostname, devHostPort); err != nil {
		return err
	}
	return PatchNextDevBind(ctx, runEnv, workingDir)
}
