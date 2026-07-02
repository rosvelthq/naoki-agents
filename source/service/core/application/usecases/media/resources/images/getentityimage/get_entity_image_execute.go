package getentityimage

import (
	"context"
	"fmt"

	"naokiagents/service/core/application/usecases/media/mediaerrs"
	getsignedurl "naokiagents/service/core/application/usecases/media/resources/images/getsignedurl"
	"naokiagents/service/core/domain/image"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	kind := image.OwnerKind(cmd.Kind)
	if !image.SingleImageKinds[kind] {
		return Response{}, fmt.Errorf("kind %q does not have a single entity image", cmd.Kind)
	}

	imageID, err := u.entities.Get(ctx, kind, cmd.OwnerID)
	if err != nil {
		return Response{}, fmt.Errorf("get entity image: %w", err)
	}
	if imageID == "" {
		return Response{}, mediaerrs.ErrImageNotFound
	}

	signed, err := u.signed.Execute(ctx, getsignedurl.Command{ImageID: imageID})
	if err != nil {
		return Response{}, err
	}

	return Response{ImageID: imageID, URL: signed.URL, ExpiresAt: signed.ExpiresAt}, nil
}
