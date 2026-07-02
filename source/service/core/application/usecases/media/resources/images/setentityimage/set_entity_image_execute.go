package setentityimage

import (
	"context"
	"fmt"

	deleteimage "naokiagents/service/core/application/usecases/media/resources/images/delete"
	"naokiagents/service/core/application/usecases/media/resources/images/upload"
	"naokiagents/service/core/domain/image"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	kind := image.OwnerKind(cmd.Kind)
	if !image.SingleImageKinds[kind] {
		return Response{}, fmt.Errorf("kind %q does not have a single entity image", cmd.Kind)
	}

	up, err := u.upload.Execute(ctx, upload.Command{
		OwnerKind:   cmd.Kind,
		OwnerID:     cmd.OwnerID,
		ContentType: cmd.ContentType,
		Size:        cmd.Size,
		Data:        cmd.Data,
		UploadedBy:  cmd.UploadedBy,
	})
	if err != nil {
		return Response{}, err
	}

	prev, err := u.entities.Set(ctx, kind, cmd.OwnerID, up.ID)
	if err != nil {
		// The image is uploaded but unreferenced; roll it back so a failed
		// repoint doesn't leak an orphan object.
		_, _ = u.remove.Execute(ctx, deleteimage.Command{ImageID: up.ID})
		return Response{}, fmt.Errorf("point entity at image: %w", err)
	}

	// Best-effort cleanup of the replaced image. A failure here leaves an
	// unreferenced image, never a broken pointer, so it is not fatal.
	if prev != "" && prev != up.ID {
		_, _ = u.remove.Execute(ctx, deleteimage.Command{ImageID: prev})
	}

	return Response{ImageID: up.ID, ObjectPath: up.ObjectPath}, nil
}
