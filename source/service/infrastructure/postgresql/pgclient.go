package postgresql

import (
	"context"
	"database/sql"
)

type contextKey struct{}

// Client wraps a *sql.DB.
// Repository adapters use Conn(ctx) to obtain the active *sql.Tx or
// fall back to the bare *sql.DB when no transaction is in progress.
type Client struct {
	DB *sql.DB
}

func New(db *sql.DB) *Client {
	return &Client{DB: db}
}

// Conn returns the *sql.Tx stored in ctx, falling back to the bare *sql.DB.
func (c *Client) Conn(ctx context.Context) Querier {
	if tx, ok := ctx.Value(contextKey{}).(*sql.Tx); ok {
		return tx
	}
	return c.DB
}

// WithTx stores a *sql.Tx in the context.
func WithTx(ctx context.Context, tx *sql.Tx) context.Context {
	return context.WithValue(ctx, contextKey{}, tx)
}

// Querier is the common subset of *sql.DB and *sql.Tx.
type Querier interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}
