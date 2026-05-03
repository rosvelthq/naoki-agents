package ecs

import (
	"context"
	"testing"

	"naokiagents/service/core/domain/naokifile"
)

func TestBuildPublishExistsRoundTrip(t *testing.T) {
	ctx := context.Background()
	b := NewBuilder()

	if _, _, ok, err := b.Exists(ctx, "fp-1"); err != nil || ok {
		t.Fatalf("Exists pre-build: ok=%v err=%v", ok, err)
	}

	d, err := b.Build(ctx, naokifile.Image{}, "fp-1")
	if err != nil || d == "" {
		t.Fatalf("Build: d=%q err=%v", d, err)
	}

	if _, _, ok, _ := b.Exists(ctx, "fp-1"); ok {
		t.Fatal("Exists should remain false until Publish")
	}

	if err := b.Verify(ctx, d, nil); err != nil {
		t.Fatalf("Verify: %v", err)
	}
	if _, err := b.Publish(ctx, d, "fp-1", "tag"); err != nil {
		t.Fatalf("Publish: %v", err)
	}

	got, ref, ok, err := b.Exists(ctx, "fp-1")
	if err != nil || !ok || got != d {
		t.Fatalf("Exists post-publish: got=%q ok=%v err=%v want=%q", got, ok, err, d)
	}
	if ref != "" {
		t.Fatalf("stub imageRef: want empty, got %q", ref)
	}
}

func TestBuildDeterministicByFingerprint(t *testing.T) {
	ctx := context.Background()
	b := NewBuilder()
	d1, _ := b.Build(ctx, naokifile.Image{}, "fp-1")
	d2, _ := b.Build(ctx, naokifile.Image{}, "fp-1")
	if d1 != d2 {
		t.Errorf("non-deterministic digest: %q vs %q", d1, d2)
	}
}

func TestEmptyArgsRejected(t *testing.T) {
	ctx := context.Background()
	b := NewBuilder()
	if _, _, _, err := b.Exists(ctx, ""); err == nil {
		t.Error("Exists empty fp: want err")
	}
	if _, err := b.Build(ctx, naokifile.Image{}, ""); err == nil {
		t.Error("Build empty fp: want err")
	}
	if err := b.Verify(ctx, "", nil); err == nil {
		t.Error("Verify empty digest: want err")
	}
	if _, err := b.Publish(ctx, "", "fp", ""); err == nil {
		t.Error("Publish empty digest: want err")
	}
	if _, err := b.Publish(ctx, "sha256:x", "", ""); err == nil {
		t.Error("Publish empty fp: want err")
	}
}
