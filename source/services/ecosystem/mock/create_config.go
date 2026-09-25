package mock

import (
	"time"

	"naokiagents/services/ecosystem/internal/pod"
)

type createConfig struct {
	Image       string
	Command     []string
	Mounts      []pod.Mount
	Ports       []pod.PortMapping
	Env         map[string]string
	WorkingDir  string
	Resources   pod.Limits
	NetworkMode pod.NetMode
	Labels      map[string]string
	JobID       string
}

type listEntry struct {
	ID        string
	Labels    map[string]string
	CreatedAt time.Time
}
