package upload

import (
	"bytes"
	"context"
	"fmt"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/storageobject"
	"naokiagents/service/core/domain/thread"
)

func (uc *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if cmd.ActorAccountID == "" {
		return Response{}, fmt.Errorf("%w", storageobject.ErrMissingActor)
	}
	if cmd.ThreadID == "" {
		return Response{}, fmt.Errorf("thread id required")
	}
	if err := storageobject.ValidateImageUpload(cmd.ContentType, cmd.Size); err != nil {
		return Response{}, err
	}
	data, err := storageobject.ReadValidatedImage(cmd.Content)
	if err != nil {
		return Response{}, err
	}
	sniffed, ok := storageobject.SniffImageContentType(data)
	if !ok {
		return Response{}, storageobject.ErrUndecodableImage
	}

	th, err := uc.tickets.GetThreadByID(ctx, cmd.ThreadID)
	if err != nil {
		return Response{}, fmt.Errorf("get thread: %w", err)
	}
	if th == nil {
		return Response{}, fmt.Errorf("thread not found: %s", cmd.ThreadID)
	}
	if th.ArchivedAt != nil {
		return Response{}, fmt.Errorf("thread not found: %s", cmd.ThreadID)
	}
	if !th.Type.AllowsHumanAttachmentUpload() {
		return Response{}, thread.ErrHumanMessageNotAllowed
	}
	if th.Type == thread.TypeAssistant {
		if th.CreatedBy == nil || *th.CreatedBy != cmd.ActorAccountID {
			return Response{}, fmt.Errorf("thread not found: %s", cmd.ThreadID)
		}
	}

	orgID := uc.currentOrg.ID()
	bucket, err := uc.buckets.GetByOrganization(ctx, orgID)
	if err != nil {
		return Response{}, fmt.Errorf("resolve organization bucket: %w", err)
	}

	obj, err := uc.objects.Store(ctx, interfaces.StoreObjectRequest{
		Bucket:         bucket,
		KeyPrefix:      fmt.Sprintf("attachments/%s", cmd.ThreadID),
		OrganizationID: orgID,
		ContentType:    sniffed,
		Size:           int64(len(data)),
		Content:        bytes.NewReader(data),
		UploadedBy:     cmd.ActorAccountID,
	})
	if err != nil {
		return Response{}, fmt.Errorf("store attachment object: %w", err)
	}

	resp := Response{ObjectID: obj.ID}
	if url, err := uc.objects.SignedURL(ctx, obj.ID); err == nil {
		resp.SignedURL = url
	}
	return resp, nil
}
