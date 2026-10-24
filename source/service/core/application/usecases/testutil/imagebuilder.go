package testutil

import (
	"context"

	"naokiagents/service/core/ports/output"
)

// MockImageBuilder fails on unexpected build operations through the embedded port.
type MockImageBuilder struct {
	output.ImageBuilder
	ResolveFn func(context.Context, string) (string, bool, error)
}

func (m *MockImageBuilder) Resolve(ctx context.Context, fingerprint string) (string, bool, error) {
	if m.ResolveFn != nil {
		return m.ResolveFn(ctx, fingerprint)
	}
	return "sha256:deadbeef", true, nil
}
