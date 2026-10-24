package main

import (
	"context"
	"testing"
)

func TestGuestResolveOncePerRequest(t *testing.T) {
	old := resolveGuestImage
	t.Cleanup(func() { resolveGuestImage = old })
	calls := 0
	resolveGuestImage = func(context.Context, string) (*guestImageSource, error) {
		calls++
		return &guestImageSource{digest: "sha256:x"}, nil
	}
	ctx := withGuestResolveCache(context.Background())
	for range 3 {
		if _, err := resolveGuestImageOnce(ctx, "example/app:1"); err != nil {
			t.Fatal(err)
		}
	}
	if calls != 1 {
		t.Fatalf("one request resolved %d times, want 1", calls)
	}
	// A new request must resolve again so a moved tag is seen.
	if _, err := resolveGuestImageOnce(withGuestResolveCache(context.Background()), "example/app:1"); err != nil || calls != 2 {
		t.Fatalf("next request calls=%d err=%v, want a fresh resolve", calls, err)
	}
	if _, err := resolveGuestImageOnce(context.Background(), "example/app:1"); err != nil || calls != 3 {
		t.Fatalf("uncached context calls=%d err=%v", calls, err)
	}
}
