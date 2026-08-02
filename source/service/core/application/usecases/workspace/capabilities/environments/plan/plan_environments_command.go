package plan

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/library/environments/phases"
)

// Service is one service resolved from NAOKIFILE content already in memory.
// Host paths (bind mounts, clone dirs) stay in presentation — core plans wiring,
// not filesystem layout on the developer machine.
type Service struct {
	Naokifile string

	// Name overrides the service's short name. Empty means derive it from the
	// NAOKIFILE's own TAG/IMAGE.NAME, the same as the platform does.
	Name string
}

// Command computes the materialization plan for a group of services without
// building images or starting anything.
type Command struct {
	interfaces.UseCaseBaseCommand

	Services []Service

	// Variables overlay the values merged from each NAOKIFILE's own environment
	// blocks (--dotenv / --envvar). They win over the file's values.
	Variables map[string]string

	// Target is the NKI tier: development | preview | production.
	Target string

	// Proxy, when set, gives routed services a public endpoint on the
	// developer's machine instead of the platform edge.
	Proxy *phases.LocalProxy

	// EnvironmentDomain and PublicBaseURL describe the platform edge. Both are
	// empty for a local run; Proxy takes their place.
	EnvironmentDomain string
	PublicBaseURL     string
}
