package set

import (
	"bytes"
	"context"
	"fmt"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/storageobject"
)

func (uc *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if cmd.AccountID == "" {
		return Response{}, fmt.Errorf("%w", storageobject.ErrMissingActor)
	}
	if err := storageobject.ValidateImageUpload(cmd.ContentType, cmd.Size); err != nil {
		return Response{}, err
	}
	// Verify the bytes are a real image before trusting the Content-Type header.
	data, err := storageobject.ReadValidatedImage(cmd.Content)
	if err != nil {
		return Response{}, err
	}

	// Account avatars live in the platform public bucket (D-20).
	bucket, err := uc.buckets.GetPlatformBySlug(ctx, storageobject.PlatformPublicSlug)
	if err != nil {
		return Response{}, fmt.Errorf("resolve platform bucket: %w", err)
	}
	if bucket.StorageName != storageobject.PlatformPublicStorageName {
		return Response{}, fmt.Errorf("%w", storageobject.ErrAvatarBucketMismatch)
	}

	obj, err := uc.objects.Store(ctx, interfaces.StoreObjectRequest{
		Bucket:      bucket,
		KeyPrefix:   "avatars/" + cmd.AccountID,
		ContentType: cmd.ContentType,
		Size:        int64(len(data)),
		Content:     bytes.NewReader(data),
		UploadedBy:  cmd.AccountID,
	})
	if err != nil {
		return Response{}, fmt.Errorf("store avatar object: %w", err)
	}

	old, err := uc.pointer.GetAccountAvatarObjectID(ctx, cmd.AccountID)
	if err != nil {
		return Response{}, fmt.Errorf("read current avatar pointer: %w", err)
	}
	if err := uc.pointer.SetAccountAvatarObjectID(ctx, cmd.AccountID, &obj.ID); err != nil {
		return Response{}, fmt.Errorf("set avatar pointer: %w", err)
	}
	// The previous avatar is now unreferenced (1:1 pointer) — remove it.
	// Best-effort: the reaper reclaims it if this fails.
	if old != "" && old != obj.ID {
		_ = uc.objects.Remove(ctx, old)
	}

	resp := Response{ObjectID: obj.ID}
	if url, err := uc.objects.SignedURL(ctx, obj.ID); err == nil {
		resp.SignedURL = url
	}
	return resp, nil
}
