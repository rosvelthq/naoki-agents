package podconformance_test

import (
	"context"
	"testing"
	"time"

	"naokiagents/service/adapters/environments/podconformance"
	"naokiagents/services/ecosystem/conformance"
)

// TestMock runs the suite against the in-memory driver. It needs nothing, so it
// is the one that keeps the wiring honest in CI: if the bridge, a declaration
// and the suite ever disagree, this fails without a substrate in sight.
func TestMock(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	conformance.Run(ctx, t, podconformance.Mock())
}

// TestDocker runs the suite against the docker daemon, booting and destroying a
// real container. It reports nothing on a machine without docker: the subject
// answers unavailable and the suite records neither a pass nor a failure.
func TestDocker(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	conformance.Run(ctx, t, podconformance.Docker())
}

// TestMicroVM runs the suite against a real nknode through the legacy client.
// It boots a microVM, so it is gated on NAOKI_CONFORMANCE_NKNODE and reports
// nothing without it.
func TestMicroVM(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	defer cancel()
	conformance.Run(ctx, t, podconformance.MicroVM())
}
