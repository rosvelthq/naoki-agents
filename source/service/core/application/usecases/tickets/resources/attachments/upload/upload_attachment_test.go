package upload_test

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"naokiagents/service/core/application/interfaces"
	currentorganization "naokiagents/service/core/application/services/currentorganization"
	"naokiagents/service/core/application/usecases/testutil"
	uploadattachment "naokiagents/service/core/application/usecases/tickets/resources/attachments/upload"
	"naokiagents/service/core/domain/storageobject"
	"naokiagents/service/core/domain/ticket"
)

func TestExecute_HappyPath_DiscussionThread(t *testing.T) {
	tickets := &testutil.MockTicketRepository{
		GetThreadByIDFn: func(_ context.Context, id string) (*ticket.Thread, error) {
			return &ticket.Thread{ID: id, TicketID: "ticket-1", Type: ticket.ThreadDiscussion}, nil
		},
	}
	buckets := &testutil.MockBucketRepository{
		GetByOrganizationFn: func(_ context.Context, orgID string) (storageobject.Bucket, error) {
			if orgID != "org-1" {
				t.Fatalf("orgID = %q", orgID)
			}
			return storageobject.Bucket{ID: "b1", OrganizationID: orgID}, nil
		},
	}
	objects := &testutil.MockObjectStorageService{
		StoreFn: func(_ context.Context, req interfaces.StoreObjectRequest) (storageobject.Object, error) {
			if req.KeyPrefix != "attachments/thread-1" {
				t.Fatalf("KeyPrefix = %q", req.KeyPrefix)
			}
			if req.OrganizationID != "org-1" || req.UploadedBy != "acc-1" {
				t.Fatalf("bad store req: %+v", req)
			}
			if req.ContentType != "image/webp" {
				t.Fatalf("ContentType = %q", req.ContentType)
			}
			return storageobject.Object{ID: "obj-1"}, nil
		},
		SignedURLFn: func(_ context.Context, objectID string) (string, error) {
			if objectID != "obj-1" {
				t.Fatalf("objectID = %q", objectID)
			}
			return "https://signed.example/obj-1", nil
		},
	}

	uc := uploadattachment.NewUseCase(objects, buckets, tickets, currentorganization.New("org-1"))
	resp, err := uc.Execute(context.Background(), uploadattachment.Command{
		ActorAccountID: "acc-1",
		ThreadID:       "thread-1",
		ContentType:    "image/webp",
		Size:           int64(len(testutil.WebPBytes)),
		Content:        bytes.NewReader(testutil.WebPBytes),
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.ObjectID != "obj-1" || resp.SignedURL != "https://signed.example/obj-1" {
		t.Fatalf("resp = %+v", resp)
	}
}

func TestExecute_SystemThread_Rejected(t *testing.T) {
	tickets := &testutil.MockTicketRepository{
		GetThreadByIDFn: func(_ context.Context, id string) (*ticket.Thread, error) {
			return &ticket.Thread{ID: id, TicketID: "ticket-1", Type: ticket.ThreadSystem}, nil
		},
	}
	objects := &testutil.MockObjectStorageService{
		StoreFn: func(context.Context, interfaces.StoreObjectRequest) (storageobject.Object, error) {
			t.Fatal("Store must not be called for SYSTEM")
			return storageobject.Object{}, nil
		},
	}
	uc := uploadattachment.NewUseCase(
		objects,
		&testutil.MockBucketRepository{},
		tickets,
		currentorganization.New("org-1"),
	)
	_, err := uc.Execute(context.Background(), uploadattachment.Command{
		ActorAccountID: "acc-1",
		ThreadID:       "thread-sys",
		ContentType:    "image/webp",
		Size:           int64(len(testutil.WebPBytes)),
		Content:        bytes.NewReader(testutil.WebPBytes),
	})
	if !errors.Is(err, ticket.ErrHumanMessageNotAllowed) {
		t.Fatalf("error = %v, want ErrHumanMessageNotAllowed", err)
	}
}

func TestExecute_AssistantThread_RequiresOwner(t *testing.T) {
	owner := "acc-owner"
	tickets := &testutil.MockTicketRepository{
		GetThreadByIDFn: func(_ context.Context, id string) (*ticket.Thread, error) {
			return &ticket.Thread{ID: id, Type: ticket.ThreadAssistant, CreatedBy: &owner}, nil
		},
	}
	uc := uploadattachment.NewUseCase(
		&testutil.MockObjectStorageService{},
		&testutil.MockBucketRepository{},
		tickets,
		currentorganization.New("org-1"),
	)
	_, err := uc.Execute(context.Background(), uploadattachment.Command{
		ActorAccountID: "acc-other",
		ThreadID:       "thread-asst",
		ContentType:    "image/webp",
		Size:           int64(len(testutil.WebPBytes)),
		Content:        bytes.NewReader(testutil.WebPBytes),
	})
	if err == nil || !strings.Contains(err.Error(), "thread not found") {
		t.Fatalf("error = %v, want thread not found", err)
	}
}

func TestExecute_MissingActor(t *testing.T) {
	uc := uploadattachment.NewUseCase(
		&testutil.MockObjectStorageService{},
		&testutil.MockBucketRepository{},
		&testutil.MockTicketRepository{},
		currentorganization.New("org-1"),
	)
	_, err := uc.Execute(context.Background(), uploadattachment.Command{
		ThreadID:    "thread-1",
		ContentType: "image/webp",
		Size:        int64(len(testutil.WebPBytes)),
		Content:     bytes.NewReader(testutil.WebPBytes),
	})
	if !errors.Is(err, storageobject.ErrMissingActor) {
		t.Fatalf("error = %v, want ErrMissingActor", err)
	}
}

func TestExecute_EmptyThreadID(t *testing.T) {
	uc := uploadattachment.NewUseCase(
		&testutil.MockObjectStorageService{},
		&testutil.MockBucketRepository{},
		&testutil.MockTicketRepository{},
		currentorganization.New("org-1"),
	)
	_, err := uc.Execute(context.Background(), uploadattachment.Command{
		ActorAccountID: "acc-1",
		ContentType:    "image/webp",
		Size:           int64(len(testutil.WebPBytes)),
		Content:        bytes.NewReader(testutil.WebPBytes),
	})
	if err == nil || !strings.Contains(err.Error(), "thread id required") {
		t.Fatalf("error = %v, want thread id required", err)
	}
}
