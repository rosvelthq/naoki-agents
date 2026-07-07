package setavatar

import (
	"bytes"
	"context"
	"fmt"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/organization"
	"naokiagents/service/core/domain/storageobject"
)

func (uc *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if cmd.AgentID == "" {
		return Response{}, fmt.Errorf("agent id is required")
	}
	if err := storageobject.ValidateImageUpload(cmd.ContentType, cmd.Size); err != nil {
		return Response{}, err
	}
	// Verify the bytes are a real image before trusting the Content-Type header.
	data, err := storageobject.ReadValidatedImage(cmd.Content)
	if err != nil {
		return Response{}, err
	}
	orgID := uc.currentOrg.ID()

	// Confirm the agent exists in this org *before* storing bytes. A blind
	// UPDATE of a missing agent would touch 0 rows yet return success, leaving
	// the client thinking it worked and the just-stored object orphaned.
	agent, err := uc.agents.GetByID(ctx, cmd.AgentID)
	if err != nil {
		return Response{}, fmt.Errorf("resolve agent: %w", err)
	}
	if agent == nil {
		return Response{}, fmt.Errorf("%w", organization.ErrAgentNotFound)
	}

	bucket, err := uc.buckets.GetByOrganization(ctx, orgID)
	if err != nil {
		return Response{}, fmt.Errorf("resolve organization bucket: %w", err)
	}

	obj, err := uc.objects.Store(ctx, interfaces.StoreObjectRequest{
		Bucket:         bucket,
		KeyPrefix:      "agents/" + cmd.AgentID,
		OrganizationID: orgID,
		ContentType:    cmd.ContentType,
		Size:           int64(len(data)),
		Content:        bytes.NewReader(data),
		UploadedBy:     cmd.ActorAccountID,
	})
	if err != nil {
		return Response{}, fmt.Errorf("store agent avatar object: %w", err)
	}

	old, err := uc.pointer.GetAgentAvatarObjectID(ctx, orgID, cmd.AgentID)
	if err != nil {
		return Response{}, fmt.Errorf("read current agent avatar pointer: %w", err)
	}
	if err := uc.pointer.SetAgentAvatarObjectID(ctx, orgID, cmd.AgentID, &obj.ID); err != nil {
		return Response{}, fmt.Errorf("set agent avatar pointer: %w", err)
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
