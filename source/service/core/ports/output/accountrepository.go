package output

import (
	"context"

	"naokiagents/service/core/domain/auth"
)

type AccountRepository interface {
	Create(ctx context.Context, account auth.Account) error
	Exists(ctx context.Context, id string) (bool, error)
	GetEmailsByAccountIDs(ctx context.Context, accountIDs []string) (map[string]string, error)
}
