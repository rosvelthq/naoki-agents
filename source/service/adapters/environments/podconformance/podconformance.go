// Package podconformance builds conformance subjects for the legacy pod
// drivers, so the suite in services/ecosystem/conformance can run against the
// real thing instead of a fake.
//
// It exists as its own module for one reason: a subject has to construct a real
// driver, so this is the only place in the tree that depends on docker's SDK,
// the AWS client and the nknode client at once. Keeping that in podbridge would
// put three substrates into the go.mod of a package whose whole job is to have
// no substrate.
//
// Every factory answers "not available here" the way the suite asks for it — a
// nil Ecosystem and a nil error — so a machine without docker, or without a
// node, reports nothing rather than inventing a pass or a failure.
package podconformance

import (
	"context"
	"os"
	"strings"

	"naokiagents/service/adapters/environments/docker"
	"naokiagents/service/adapters/environments/microvm"
	"naokiagents/service/adapters/environments/mock"
	"naokiagents/service/adapters/environments/podbridge"
	"naokiagents/services/ecosystem"
	"naokiagents/services/ecosystem/conformance"
)

// DefaultImage is what the subjects boot when NAOKI_CONFORMANCE_IMAGE is unset.
// Small, present on most machines, and it does nothing on its own — the suite
// only needs a unit that comes up.
const DefaultImage = "docker.io/library/alpine:3.20"

// Image is the image the subjects boot. NAOKI_CONFORMANCE_IMAGE overrides it,
// which is how the same suite runs against a workspace image instead.
func Image() string {
	if v := strings.TrimSpace(os.Getenv("NAOKI_CONFORMANCE_IMAGE")); v != "" {
		return v
	}
	return DefaultImage
}

// Mock is the subject that needs nothing. It is not a substitute for a real
// driver — it proves the bridge and the declaration agree, and it is the one
// subject that runs on a machine with no docker and no node.
func Mock() conformance.Subject {
	return conformance.Subject{
		Name:  "mock/podbridge",
		Image: Image(),
		Argv:  []string{"/bin/true"},
		New: func(context.Context) (ecosystem.Ecosystem, func(), error) {
			driver := mock.NewProvider()
			bridge, err := podbridge.New(driver, podbridge.Mock)
			if err != nil {
				return nil, nil, err
			}
			return bridge, func() { _ = driver.Close() }, nil
		},
	}
}

// Docker is the subject that needs a running daemon. NewProvider dials it, so a
// machine without docker fails there and the subject reports unavailable rather
// than failing the suite: "no docker here" is not a conformance verdict.
func Docker() conformance.Subject {
	return conformance.Subject{
		Name:  "docker/podbridge",
		Image: Image(),
		Argv:  []string{"/bin/true"},
		New: func(ctx context.Context) (ecosystem.Ecosystem, func(), error) {
			driver, err := docker.NewProvider(ctx, docker.Config{
				ResourceNamePrefix: "nkconf-",
				Labels:             map[string]string{"naoki.phase": "conformance"},
			})
			if err != nil {
				return nil, nil, nil
			}
			bridge, buildErr := podbridge.New(driver, podbridge.Docker)
			if buildErr != nil {
				_ = driver.Close()
				return nil, nil, buildErr
			}
			return bridge, func() { _ = driver.Close() }, nil
		},
	}
}

// MicroVM is the subject for the legacy nknode client, and it is the one worth
// running for a reason that has nothing to do with the legacy driver's own
// quality: services/ecosystem/remote speaks the same protocol to the same node.
// Pointing both at one node through one suite is how "the new driver is a
// faithful replacement" stops being an assertion.
//
// It needs a node. NAOKI_CONFORMANCE_NKNODE names it, and without that the
// subject reports unavailable.
func MicroVM() conformance.Subject {
	return conformance.Subject{
		Name:  "microvm/podbridge",
		Image: Image(),
		Argv:  []string{"/bin/true"},
		New: func(context.Context) (ecosystem.Ecosystem, func(), error) {
			url := strings.TrimSpace(os.Getenv("NAOKI_CONFORMANCE_NKNODE"))
			if url == "" {
				return nil, nil, nil
			}
			driver, err := microvm.NewProvider(microvm.Config{NodeURL: url})
			if err != nil {
				return nil, nil, err
			}
			bridge, buildErr := podbridge.New(driver, podbridge.MicroVM)
			if buildErr != nil {
				_ = driver.Close()
				return nil, nil, buildErr
			}
			return bridge, func() { _ = driver.Close() }, nil
		},
	}
}
