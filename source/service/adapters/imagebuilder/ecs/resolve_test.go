package ecs

import (
	"context"
	"testing"

	"naokiagents/service/core/domain/naokifile"
)

func TestResolvePublishedFingerprint(t *testing.T) {
	ctx := context.Background()
	b := NewBuilder()
	if _, found, err := b.Resolve(ctx, "fp"); err != nil || found {
		t.Fatalf("found=%v err=%v", found, err)
	}
	d, err := b.Build(ctx, naokifile.Image{}, "fp")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b.Publish(ctx, d, "fp", ""); err != nil {
		t.Fatal(err)
	}
	ref, found, err := b.Resolve(ctx, "fp")
	if err != nil || !found || ref != string(d) {
		t.Fatalf("ref=%q found=%v err=%v", ref, found, err)
	}
	if _, _, err := b.Resolve(ctx, ""); err == nil {
		t.Fatal("expected invalid fingerprint error")
	}
}
