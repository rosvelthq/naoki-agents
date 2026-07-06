package setlogo

import (
	"bytes"
	"context"
	"fmt"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/storageobject"
)

func (uc *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if err := storageobject.ValidateImageUpload(cmd.ContentType, cmd.Size); err != nil {
		return Response{}, err
	}
	// Verify the bytes are a real image before trusting the Content-Type header.
	data, err := storageobject.ReadValidatedImage(cmd.Content)
	if err != nil {
		return Response{}, err
	}
	orgID := uc.currentOrg.ID()

	bucket, err := uc.buckets.GetByOrganization(ctx, orgID)
	if err != nil {
		return Response{}, fmt.Errorf("resolve organization bucket: %w", err)
	}

	obj, err := uc.objects.Store(ctx, interfaces.StoreObjectRequest{
		Bucket:         bucket,
		KeyPrefix:      "logo",
		OrganizationID: orgID,
		ContentType:    cmd.ContentType,
		Size:           int64(len(data)),
		Content:        bytes.NewReader(data),
		UploadedBy:     cmd.ActorAccountID,
	})
	if err != nil {
		return Response{}, fmt.Errorf("store logo object: %w", err)
	}

	old, err := uc.pointer.GetLogoObjectID(ctx, orgID)
	if err != nil {
		return Response{}, fmt.Errorf("read current logo pointer: %w", err)
	}
	if err := uc.pointer.SetLogoObjectID(ctx, orgID, &obj.ID); err != nil {
		return Response{}, fmt.Errorf("set logo pointer: %w", err)
	}
	if old != "" && old != obj.ID {
		_ = uc.objects.Remove(ctx, old)
	}

	resp := Response{ObjectID: obj.ID}
	if url, err := uc.objects.SignedURL(ctx, obj.ID); err == nil {
		resp.SignedURL = url
	}
	return resp, nil
}
