package mock

import (
	"time"

	"naokiagents/service/core/ports/output"
)

type createConfig struct {
	Image       string
	Command     []string
	Mounts      []output.Mount
	Ports       []output.PortMapping
	Env         map[string]string
	WorkingDir  string
	Resources   output.ResourceLimits
	NetworkMode output.NetworkMode
	Labels      map[string]string
	JobID       string
}

type listEntry struct {
	ID        string
	Labels    map[string]string
	CreatedAt time.Time
}
