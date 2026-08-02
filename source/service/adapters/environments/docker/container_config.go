package docker

import (
	"time"

	"naokiagents/service/core/ports/output"
)

// containerConfig is the adapter-local create payload (not a port type).
type containerConfig struct {
	Image          string
	Command        []string
	Mounts         []output.Mount
	Ports          []output.PortMapping
	Env            map[string]string
	WorkingDir     string
	Resources      output.ResourceLimits
	NetworkMode    output.NetworkMode
	Labels         map[string]string
	JobID          string
	NetworkAliases []string
}

type containerInfo struct {
	ID        string
	Labels    map[string]string
	CreatedAt time.Time
}
