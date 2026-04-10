package output

import "context"

type Tx interface {
	Commit() error
	Rollback() error
}

type TxManager interface {
	Begin(ctx context.Context) (context.Context, Tx, error)
}
