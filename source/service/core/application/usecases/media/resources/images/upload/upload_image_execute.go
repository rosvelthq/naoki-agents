package upload

import (
	"context"
	"errors"
	"fmt"
	"path"

	"naokiagents/service/core/domain/image"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	kind := image.OwnerKind(cmd.OwnerKind)
	if err := image.ValidateUpload(kind, cmd.OwnerID, cmd.ContentType, cmd.Size); err != nil {
		return Response{}, err
	}
	if cmd.Data == nil {
		return Response{}, errors.New("data is required")
	}

	contentType := image.NormalizeContentType(cmd.ContentType)
	img := image.Image{
		Owner:       image.OwnerRef{Kind: kind, ID: cmd.OwnerID},
		Bucket:      u.bucket,
		ContentType: contentType,
		Size:        cmd.Size,
		Checksum:    cmd.Checksum,
		UploadedBy:  cmd.UploadedBy,
	}

	// The id is database-generated (uuidv7) and the object key derives
	// from it, so metadata is inserted first. The insert is committed
	// before the (non-transactional) blob write; if that write fails the
	// row is deleted so metadata never dangles pointing at absent bytes.
	txCtx, tx, err := u.txMgr.Begin(ctx)
	if err != nil {
		return Response{}, fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback()

	id, err := u.images.Create(txCtx, img)
	if err != nil {
		return Response{}, fmt.Errorf("create image metadata: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return Response{}, fmt.Errorf("commit tx: %w", err)
	}

	key := path.Join(u.org.ID(), string(kind), id)
	if err := u.blob.Put(ctx, key, cmd.Data, contentType, cmd.Size); err != nil {
		if delErr := u.images.Delete(ctx, id); delErr != nil {
			return Response{}, fmt.Errorf("put object: %w (compensating metadata delete failed: %v)", err, delErr)
		}
		return Response{}, fmt.Errorf("put object: %w", err)
	}

	return Response{
		ID:          id,
		ObjectPath:  key,
		Bucket:      u.bucket,
		ContentType: contentType,
		Size:        cmd.Size,
	}, nil
}
