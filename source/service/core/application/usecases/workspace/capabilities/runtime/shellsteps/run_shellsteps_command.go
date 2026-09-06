package shellsteps

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/naokifile"
	"naokiagents/service/core/ports/output"
	"naokiagents/service/core/ports/output/pod"
)

// Command runs /bin/sh -c for each RUN in Script order (sequential flatten).
type Command struct {
	interfaces.UseCaseBaseCommand

	Pod pod.Pod
	WorkingDir  string
	Script      naokifile.Script

	Emit func(stdout, stderr string) `json:"-"`

	// Logger, if set, receives a "step_output" Debug record per executed step.
	// Output is redacted using SecretValues and EnvValues before logging.
	Logger output.Logger `json:"-"`

	// SecretValues are redacted from step output before it reaches Logger.
	SecretValues map[string]string `json:"-"`

	// EnvValues are redacted from step output before it reaches Logger.
	// Regular env vars (non-secret) can still contain account IDs, URLs, etc.
	EnvValues map[string]string `json:"-"`
}

// Response aggregates stdout across steps and stderr from the failing/last infra step.
