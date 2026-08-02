package plan

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/library/environments/phases"
)

// ServicePlan is one service's resolved wiring.
type ServicePlan struct {
	Slug      string
	ShortName string

	// Routed is true when the service declares an external port and therefore
	// gets a public hostname.
	Routed        bool
	ContainerPort int
	RouteID       string
	PublicURL     string

	// Env is what the environment would receive: the NAOKIFILE's own variables,
	// then Command.Variables, then peer service URLs, then the NKI__* wiring.
	Env map[string]string
}

// Response is the plan. It is pure data — nothing was created to produce it.
type Response struct {
	interfaces.UseCaseBaseResponse

	// Services are sorted by Slug so the plan is stable across runs.
	Services []ServicePlan

	// NKI is the flattened group-scoped NKI__* namespace.
	NKI map[string]string

	// Peers maps each peer service's env var name to its in-network URL.
	Peers map[string]string

	// Group is the resolved wiring the plan was rendered from. `up` boots from
	// this exact value, which is what keeps dry-run and runtime honest: they
	// cannot disagree, because there is only one resolution.
	Group phases.Group
}
