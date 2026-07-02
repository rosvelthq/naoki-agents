package getsignedurl

import (
	"context"
	"errors"
	"fmt"

	"naokiagents/service/core/application/usecases/media/mediaerrs"
	"naokiagents/service/core/ports/output"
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

	url, err := u.blob.SignedURL(ctx, img.ObjectPath, u.ttl)
	if err != nil {
		if errors.Is(err, output.ErrObjectNotFound) {
			return Response{}, mediaerrs.ErrImageNotFound
		}
		return Response{}, fmt.Errorf("sign url: %w", err)
	}

	return Response{URL: url, ExpiresAt: u.now().Add(u.ttl)}, nil
}
