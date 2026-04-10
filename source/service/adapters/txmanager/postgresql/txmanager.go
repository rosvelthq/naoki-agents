package postgresql

import (
	"context"
	"fmt"

	"naokiagents/service/core/ports/output"
	"naokiagents/service/infrastructure/postgresql"
)

var _ output.TxManager = (*TxManager)(nil)

type TxManager struct {
	pg *postgresql.Client
}

func NewTxManager(pg *postgresql.Client) *TxManager {
	return &TxManager{pg: pg}
}

func (m *TxManager) Begin(ctx context.Context) (context.Context, output.Tx, error) {
	tx, err := m.pg.DB.BeginTx(ctx, nil)
	if err != nil {
		return ctx, nil, fmt.Errorf("begin tx: %w", err)
	}
	txCtx := postgresql.WithTx(ctx, tx)
	return txCtx, tx, nil
}
