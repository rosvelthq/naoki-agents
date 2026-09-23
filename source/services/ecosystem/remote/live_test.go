package remote_test

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"naokiagents/services/ecosystem"
	"naokiagents/services/ecosystem/conformance"
	"naokiagents/services/ecosystem/remote"
)

// This file is the first time anything in this service touches real hardware.
// Everything else here is proven against fakes and httptest, which says the
// driver is self-consistent and says nothing about whether a microVM boots.
//
// It runs only when NAOKI_LIVE_NKNODE points at a node, so it is a skip in CI
// and a real measurement on a machine that has one:
//
//	NAOKI_LIVE_NKNODE=http://127.0.0.1:8090 \
//	NAOKI_LIVE_IMAGE=host.lima.internal:11032/naoki/dev/naoki-boot:spike \
//	go test -C source/services/ecosystem -run Live -v ./remote/
func liveNode(t *testing.T) (string, string) {
	t.Helper()
	url := os.Getenv("NAOKI_LIVE_NKNODE")
	if url == "" {
		t.Skip("NAOKI_LIVE_NKNODE is not set; this test needs a real node")
	}
	image := os.Getenv("NAOKI_LIVE_IMAGE")
	if image == "" {
		t.Skip("NAOKI_LIVE_IMAGE is not set; the suite needs an image the node can boot")
	}
	return url, image
}

// TestLive_Conformance runs the shared suite against a real nknode. This is the
// measurement step 03 exists to produce: not "the driver agrees with itself",
// but "the driver and a real node agree".
func TestLive_Conformance(t *testing.T) {
	url, image := liveNode(t)

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	defer cancel()

	rec := &conformance.Recorder{}
	conformance.Run(ctx, rec, conformance.Subject{
		Name:  "remote/nknode",
		Image: image,
		Argv:  []string{"/bin/sh", "-c", "echo conformance"},
		New: func(context.Context) (ecosystem.Ecosystem, func(), error) {
			d, err := remote.New(url, remote.WithProvisionTimeout(10*time.Minute))
			if err != nil {
				return nil, nil, err
			}
			return d, func() {}, nil
		},
	})

	for _, f := range rec.Failures {
		t.Errorf("%s", f)
	}
	if !rec.Failed() {
		t.Log("conformance: the live node honours every scenario the suite checks")
	}
}

// TestLive_UncodedErrorFallsBackToTheStatus is the compatibility path proven
// against the thing it was written for. The node running today predates the
// code field: it answers a missing project with {"error":"not found"} and no
// code at all, so the driver has only the 404 to go on.
func TestLive_UncodedErrorFallsBackToTheStatus(t *testing.T) {
	url, _ := liveNode(t)

	driver, err := remote.New(url)
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	_, err = driver.Inspect(ctx, "zz-conformance-never-provisioned")
	if !ecosystem.IsCode(err, ecosystem.CodeNotFound) {
		t.Fatalf("Inspect on a missing project: code = %q, want NOT_FOUND (err: %v)",
			ecosystem.CodeOf(err), err)
	}

	var e *ecosystem.Error
	if !errors.As(err, &e) {
		t.Fatalf("err is not an *ecosystem.Error: %v", err)
	}
	if !e.CodeFromStatus() {
		t.Error("the live node sent a code; this test is about the node that does not, " +
			"so either the node was upgraded or the fallback stopped being exercised")
	} else {
		t.Log("the code came from the 404, as expected against a node that predates the field")
	}
}

// TestLive_DestroyIsIdempotentOnARealNode.
func TestLive_DestroyIsIdempotentOnARealNode(t *testing.T) {
	url, _ := liveNode(t)

	driver, err := remote.New(url)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if err := driver.Destroy(ctx, "zz-conformance-never-provisioned"); err != nil {
		t.Fatalf("Destroy on a project that never existed returned %v; the contract says nil", err)
	}
}
