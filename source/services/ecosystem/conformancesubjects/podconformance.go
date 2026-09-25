// Package podconformance builds conformance subjects for the in-process
// adapters, so the suite in services/ecosystem/conformance can run against the
// real thing instead of a fake.
//
// It exists as its own module for one reason: a subject has to construct a real
// driver, so this is the only place in the tree that depends on docker's SDK,
// the AWS client and the nknode client at once. Keeping it here avoids putting
// substrates into the go.mod of the contract package.
//
// Every factory answers "not available here" the way the suite asks for it — a
// nil Ecosystem and a nil error — so a machine without docker, or without a
// node, reports nothing rather than inventing a pass or a failure.
package podconformance

import (
	"context"
	"errors"
	"os"
	"strings"

	"naokiagents/services/ecosystem"
	"naokiagents/services/ecosystem/conformance"
	"naokiagents/services/ecosystem/docker"
	"naokiagents/services/ecosystem/mock"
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
// driver — it proves the adapter and the declaration agree, and it is the one
// subject that runs on a machine with no docker and no node.
func Mock() conformance.Subject {
	return conformance.Subject{
		Name:  "mock",
		Image: Image(),
		Argv:  []string{"/bin/true"},
		New: func(context.Context) (ecosystem.Ecosystem, func(), error) {
			adapter, err := mock.New()
			if err != nil {
				return nil, nil, err
			}
			return adapter, func() { _ = adapter.Close() }, nil
		},
	}
}

// Docker is the subject that needs a running daemon. New dials it, so a
// machine without docker fails there and the subject reports unavailable rather
// than failing the suite: "no docker here" is not a conformance verdict.
func Docker() conformance.Subject {
	return conformance.Subject{
		Name:  "docker",
		Image: Image(),
		Argv:  []string{"/bin/true"},
		New: func(ctx context.Context) (ecosystem.Ecosystem, func(), error) {
			adapter, err := docker.New(ctx, docker.Config{
				ResourceNamePrefix: "nkconf-",
				Labels:             map[string]string{"naoki.phase": "conformance"},
			})
			if errors.Is(err, docker.ErrUnavailable) {
				// No daemon here. That is not a conformance verdict.
				return nil, nil, nil
			}
			if err != nil {
				// Anything else — a declaration the bridge refuses, say — is a
				// defect, and reporting it as unavailable would make the suite go
				// green on exactly the kind of bug it exists to catch.
				return nil, nil, err
			}
			return adapter, func() { _ = adapter.Close() }, nil
		},
	}
}
