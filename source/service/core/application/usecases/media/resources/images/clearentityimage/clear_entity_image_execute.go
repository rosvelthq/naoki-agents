package clearentityimage

import (
	"context"
	"fmt"

	deleteimage "naokiagents/service/core/application/usecases/media/resources/images/delete"
	"naokiagents/service/core/domain/image"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	kind := image.OwnerKind(cmd.Kind)
	if !image.SingleImageKinds[kind] {
		return Response{}, fmt.Errorf("kind %q does not have a single entity image", cmd.Kind)
	}

	prev, err := u.entities.Set(ctx, kind, cmd.OwnerID, "")
	if err != nil {
		return Response{}, fmt.Errorf("clear entity image pointer: %w", err)
	}
	if prev != "" {
		if _, err := u.remove.Execute(ctx, deleteimage.Command{ImageID: prev}); err != nil {
			return Response{}, fmt.Errorf("delete cleared image: %w", err)
		}
	}
	return Response{}, nil
}
