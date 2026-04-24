package kata

import (
	"errors"
	"fmt"
	"os"
	"testing"

	"github.com/containerd/errdefs"
	"naokiagents/service/core/ports/output"
)

func TestWrapDialErr(t *testing.T) {
	t.Parallel()
	err := errors.New("connection refused")
	w := wrapDialErr(err)
	if !errors.Is(w, output.ErrRuntimeUnavailable) {
		t.Fatalf("got %v, want Is ErrRuntimeUnavailable", w)
	}
	if wrapDialErr(nil) != nil {
		t.Fatal("expected nil")
	}
}

func TestWrapPullErr(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		err  error
		is   error
	}{
		{"not found", fmt.Errorf("resolve: %w", errdefs.ErrNotFound), output.ErrImageNotFound},
		{"unavailable", fmt.Errorf("registry: %w", errdefs.ErrUnavailable), output.ErrRuntimeUnavailable},
		{"invalid arg", fmt.Errorf("bad ref: %w", errdefs.ErrInvalidArgument), output.ErrImageNotFound},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			w := wrapPullErr(tc.err)
			if !errors.Is(w, tc.is) {
				t.Fatalf("got %v, want Is %v", w, tc.is)
			}
		})
	}
	if wrapPullErr(nil) != nil {
		t.Fatal("expected nil")
	}
}

func TestTranslateFSErr(t *testing.T) {
	t.Parallel()
	err := translateFSErr(os.ErrNotExist)
	if !errors.Is(err, output.ErrContainerNotFound) {
		t.Fatalf("got %v", err)
	}
	if translateFSErr(nil) != nil {
		t.Fatal("nil")
	}
}

func TestWrapContainerdErr(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		err  error
		is   error
	}{
		{"not found", fmt.Errorf("no container: %w", errdefs.ErrNotFound), output.ErrContainerNotFound},
		{"unavailable", fmt.Errorf("backend: %w", errdefs.ErrUnavailable), output.ErrRuntimeUnavailable},
		{"resource exhausted", fmt.Errorf("oom: %w", errdefs.ErrResourceExhausted), output.ErrResourceExhausted},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			w := wrapContainerdErr(tc.err)
			if !errors.Is(w, tc.is) {
				t.Fatalf("got %v, want Is %v", w, tc.is)
			}
		})
	}
	if wrapContainerdErr(nil) != nil {
		t.Fatal("expected nil")
	}

	t.Run("unknown passes through", func(t *testing.T) {
		t.Parallel()
		plain := errors.New("something else")
		if wrapContainerdErr(plain) != plain {
			t.Fatal("expected same error")
		}
	})
}
