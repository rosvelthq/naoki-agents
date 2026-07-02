package delete

import (
	"context"
	"fmt"

	"naokiagents/service/core/application/usecases/media/mediaerrs"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if cmd.ImageID == "" {
		return Response{}, mediaerrs.ErrImageNotFound
	}

	img, err := u.images.GetByID(ctx, cmd.ImageID)
	if err != nil {
		return Response{}, fmt.Errorf("get image: %w", err)
	}
	if img == nil {
		return Response{}, mediaerrs.ErrImageNotFound
	}

	txCtx, tx, err := u.txMgr.Begin(ctx)
	if err != nil {
		return Response{}, fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback()

	if err := u.images.Delete(txCtx, cmd.ImageID); err != nil {
		return Response{}, fmt.Errorf("delete image metadata: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return Response{}, fmt.Errorf("commit tx: %w", err)
	}

	if err := u.blob.Delete(ctx, img.ObjectPath); err != nil {
		return Response{}, fmt.Errorf("delete object: %w", err)
	}
	return Response{}, nil
}
