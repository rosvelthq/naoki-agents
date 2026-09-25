package docker

import (
	"time"

	"naokiagents/services/ecosystem/internal/pod"
)

// containerConfig is the adapter-local create payload (not a port type).
type containerConfig struct {
	Image          string
	Command        []string
	Mounts         []pod.Mount
	Ports          []pod.PortMapping
	Env            map[string]string
	WorkingDir     string
	Resources      pod.Limits
	NetworkMode    pod.NetMode
	Labels         map[string]string
	JobID          string
	NetworkAliases []string
}

type containerInfo struct {
	ID        string
	Labels    map[string]string
	CreatedAt time.Time
}
