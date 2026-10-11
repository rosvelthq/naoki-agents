package localregistry

import (
	"context"
	"os"
	"testing"
	"time"

	"naokiagents/service/core/domain/naokifile"
)

// TestEngineAlive drives the REAL OCI path end to end against a live Docker
// daemon and the local compose registry (docker compose up -d compose-registry):
// Dockerfile generation -> docker build -> verify in an ephemeral container ->
// docker push -> registry manifest digest. It proves the NAOKIFILE engine
// actually materializes and publishes an image, independent of the Lab UI,
// the DB, and the worker/job plumbing.
//
// Manual only: gated behind NAOKI_ENGINE_PROOF so `go test ./...` skips it.
//
//	NAOKI_ENGINE_PROOF=1 go test -run TestEngineAlive -v ./...
func TestEngineAlive(t *testing.T) {
	if os.Getenv("NAOKI_ENGINE_PROOF") == "" {
		t.Skip("set NAOKI_ENGINE_PROOF=1 to run the live Docker+registry engine proof")
	}

	b, err := New(Config{RegistryHost: "127.0.0.1:11032", PlainHTTP: true})
	if err != nil {
		t.Fatalf("new builder: %v", err)
	}

	img := naokifile.Image{
		Name:    "naoki-engine-proof",
		Base:    "alpine:3.20",
		Workdir: "/app",
		Build: naokifile.Script{
			{Kind: naokifile.ActionRun, Run: "echo naoki-engine-alive > /naoki-proof.txt && cat /naoki-proof.txt"},
		},
		Verify: naokifile.Script{
			{Kind: naokifile.ActionRun, Run: "test -f /naoki-proof.txt && grep -q naoki-engine-alive /naoki-proof.txt"},
		},
		Cmd: []string{"/bin/sh", "-c", "cat /naoki-proof.txt"},
	}
	fp := naokifile.Fingerprint(naokifile.Naokifile{Compiler: "nscript-v2", Tag: "proof", Image: img})
	t.Logf("fingerprint = %s", fp)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	tBuild := time.Now()
	d, err := b.Build(ctx, img, fp)
	if err != nil {
		t.Fatalf("BUILD failed (engine is NOT alive): %v", err)
	}
	t.Logf("BUILD ok in %s -> config digest %s", time.Since(tBuild).Round(time.Millisecond), d)

	if err := b.Verify(ctx, d, img.Verify); err != nil {
		t.Fatalf("VERIFY failed: %v", err)
	}
	t.Logf("VERIFY ok (ran verify step inside ephemeral container)")

	ref, err := b.Publish(ctx, d, fp, "engine-alive")
	if err != nil {
		t.Fatalf("PUBLISH failed: %v", err)
	}
	t.Logf("PUBLISH ok -> pullable ref %s", ref)

	dg, existsRef, found, err := b.Exists(ctx, fp)
	if err != nil {
		t.Fatalf("EXISTS probe failed: %v", err)
	}
	if !found {
		t.Fatalf("EXISTS reported not-found after publish (registry did not persist manifest)")
	}
	t.Logf("EXISTS ok -> registry has manifest %s at %s", dg, existsRef)

	t.Logf("ENGINE ALIVE: NAOKIFILE image built, verified, and published to the OCI registry end to end.")
}
