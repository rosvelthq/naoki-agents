package wire

import (
	"fmt"
	"strings"

	podbridge "naokiagents/service/adapters/environments/podbridge"
	"naokiagents/service/core/ports/output/pod"
	"naokiagents/service/presentation/service/internal/bootstrap/dependencies"
	"naokiagents/services/ecosystem"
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
func buildEcosystem(providerMode string, driver pod.Driver) (dependencies.EcosystemService, error) {
	if driver == nil {
		return nil, nil
	}
	decl, ok := ecosystemDeclarationFor(providerMode)
	if !ok {
		return nil, fmt.Errorf("no ecosystem capability declaration for pod driver mode %q", providerMode)
	}
	svc, err := podbridge.New(driver, decl, podbridge.WithStableRefs())
	if err != nil {
		return nil, fmt.Errorf("ecosystem service over %q driver: %w", providerMode, err)
	}
	return svc, nil
}

// ecosystemDeclarationFor maps the configured driver to what that driver
// honours. The declarations live with the bridge because they are a property of
// the pair: some capabilities exist only because the bridge supplies them.
func ecosystemDeclarationFor(providerMode string) (ecosystem.Declaration, bool) {
	switch strings.TrimSpace(strings.ToLower(providerMode)) {
	case "docker":
		return podbridge.Docker, true
	case "microvm":
		return podbridge.MicroVM, true
	case "aws-lambda":
		return podbridge.AWSLambda, true
	case "mock":
		return podbridge.Mock, true
	default:
		return ecosystem.Declaration{}, false
	}
}
