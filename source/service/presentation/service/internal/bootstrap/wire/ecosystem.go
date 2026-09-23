package wire

import (
	"fmt"
	"strings"

	"naokiagents/service/presentation/service/internal/bootstrap/config"
	"naokiagents/service/presentation/service/internal/bootstrap/dependencies"
	"naokiagents/services/ecosystem"
	"naokiagents/services/ecosystem/pod"
	podbridge "naokiagents/services/ecosystem/podbridge"
	"naokiagents/services/ecosystem/remote"
)

// buildEcosystem adapts the configured pod driver to the Ecosystems service
// contract, so consumers can be migrated off the legacy port one at a time
// instead of all at once.
//
// This is the seam the migration was designed around: rulecheck deliberately
// exempts source/service/ from the rule that only a composition root may name
// another service's constructor, precisely so the old tree's own DI can wire the
// new service. Nothing about the drivers changes here.
//
// Stable refs, and that matters. The product addresses an ecosystem by a
// coordinate it derives — the environments proxy resolves an upstream with
// ReachableAddr(containerRef, pod.EcosystemID(row.ID), port) — rather than by a
// ref it stored. A ref carrying an incarnation suffix would create a network
// nobody looks for afterwards. podbridge.WithStableRefs keeps the ref equal to
// the name it was given and, because it can then no longer promise that a
// destroyed ecosystem's old refs stop resolving, drops CapIncarnationRefs from
// what it reports.
func buildEcosystem(envCfg config.EnvironmentsConfig, driver pod.Driver) (dependencies.EcosystemService, error) {
	mode := strings.TrimSpace(strings.ToLower(envCfg.ProviderMode))

	// Metal speaks the contract directly. There is no pod.Driver under this and
	// no bridge over it: services/ecosystem/remote implements the contract against
	// the same nknode the legacy microvm driver talked to, with a declaration that
	// is a strict superset of what that driver reports through the bridge today
	// (it adds CapTTL and CapDiskLimit; the CapIncarnationRefs it lacks is the one
	// WithStableRefs already strips).
	//
	// The config key stays INTERNAL__POD__DRIVER=microvm so no deployment has to
	// be touched to get here.
	//
	// One behaviour does change, and it is the point rather than a side effect:
	// TTL now comes from the Spec the caller passed instead of a single
	// INTERNAL__ENVIRONMENT__MICROVM__TTL_MINUTES for every ecosystem. The product
	// already asks for a TTL everywhere it provisions; the legacy driver dropped it
	// on the floor and told the node its own number. One knob that the product
	// agrees with beats two that disagree.
	// microvm-legacy is the rollback, and it exists only until the contract driver
	// has run in production. Nothing has exercised it outside conformance yet, so a
	// way back that costs one environment variable is worth one extra mode for a
	// release. Delete this arm, and the legacy driver with it, once "microvm" has
	// carried real traffic long enough to trust.
	if mode == "microvm-legacy" {
		mode = "microvm"
		envCfg.ProviderMode = "microvm"
		if driver == nil {
			return nil, fmt.Errorf("microvm-legacy: no legacy driver was built")
		}
		decl, ok := ecosystemDeclarationFor(mode)
		if !ok {
			return nil, fmt.Errorf("no ecosystem capability declaration for pod driver mode %q", mode)
		}
		svc, err := podbridge.New(driver, decl, podbridge.WithStableRefs())
		if err != nil {
			return nil, fmt.Errorf("ecosystem service over legacy microvm driver: %w", err)
		}
		return svc, nil
	}

	if mode == "microvm" {
		host, repo := microvmPullRefBase(envCfg.OCI)
		svc, err := remote.New(
			envCfg.MicroVM.NodeURL,
			remote.WithProvisionTimeout(envCfg.MicroVM.ProvisionTimeout),
			remote.WithRequestTimeout(envCfg.MicroVM.RequestTimeout),
			remote.WithDestroyTimeout(envCfg.MicroVM.DeleteTimeout),
			remote.WithTTLMinutes(envCfg.MicroVM.TTLMinutes),
			remote.WithPullRefBase(host, repo),
		)
		if err != nil {
			return nil, fmt.Errorf("metal ecosystem service: %w", err)
		}
		return svc, nil
	}

	if driver == nil {
		return nil, nil
	}
	decl, ok := ecosystemDeclarationFor(mode)
	if !ok {
		return nil, fmt.Errorf("no ecosystem capability declaration for pod driver mode %q", envCfg.ProviderMode)
	}
	svc, err := podbridge.New(driver, decl, podbridge.WithStableRefs())
	if err != nil {
		return nil, fmt.Errorf("ecosystem service over %q driver: %w", envCfg.ProviderMode, err)
	}
	return svc, nil
}

// ecosystemDeclarationFor maps the configured driver to what that driver
// honours. The declarations live with the bridge because they are a property of
// the pair: some capabilities exist only because the bridge supplies them.
func ecosystemDeclarationFor(providerMode string) (ecosystem.Declaration, bool) {
	switch strings.TrimSpace(strings.ToLower(providerMode)) {
	case "docker":
		// Disk limits are not promised (no CapDiskLimit); see docker/resources.go.
		return podbridge.Docker, true
	case "microvm":
		return podbridge.MicroVM, true
	case "mock":
		return podbridge.Mock, true
	default:
		return ecosystem.Declaration{}, false
	}
}
