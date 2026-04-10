package output

import (
	"context"

	"naokiagents/core/ports"
)

type AuthProvider interface {
	CurrentAccount(ctx context.Context) (*ports.Account, error)
}
