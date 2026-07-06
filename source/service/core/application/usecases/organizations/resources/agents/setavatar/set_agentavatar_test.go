package setavatar_test

import (
	"bytes"
	"context"
	"errors"
	"testing"

	"naokiagents/service/core/application/interfaces"
	currentorganization "naokiagents/service/core/application/services/currentorganization"
	set "naokiagents/service/core/application/usecases/organizations/resources/agents/setavatar"
	"naokiagents/service/core/application/usecases/testutil"
	"naokiagents/service/core/domain/organization"
	"naokiagents/service/core/domain/storageobject"
)

func existingAgents() *testutil.MockOrgAgentRepository {
	return &testutil.MockOrgAgentRepository{
		GetByIDFn: func(_ context.Context, id string) (*organization.Agent, error) {
			return &organization.Agent{ID: id, OrganizationID: "org-1"}, nil
		},
	}
}

func TestSetAgentAvatar_StoresUnderAgentPrefix(t *testing.T) {
	buckets := &testutil.MockBucketRepository{
		GetByOrganizationFn: func(_ context.Context, orgID string) (storageobject.Bucket, error) {
			return storageobject.Bucket{ID: "b1", ScopeKind: storageobject.ScopeOrganization, OrganizationID: orgID, StorageName: storageobject.OrganizationStorageName(orgID)}, nil
		},
	}
	objects := &testutil.MockObjectStorageService{
		StoreFn: func(_ context.Context, req interfaces.StoreObjectRequest) (storageobject.Object, error) {
			if req.KeyPrefix != "agents/agent-9" || req.OrganizationID != "org-1" {
				t.Fatalf("bad req: %+v", req)
			}
			return storageobject.Object{ID: "obj-new"}, nil
		},
	}
	var setTo *string
	ptr := &testutil.MockAgentAvatarPointer{
		SetFn: func(_ context.Context, _, _ string, id *string) error { setTo = id; return nil },
	}
	uc := set.NewUseCase(objects, buckets, existingAgents(), ptr, currentorganization.New("org-1"))
	resp, err := uc.Execute(context.Background(), set.Command{ActorAccountID: "acc-1", AgentID: "agent-9", ContentType: "image/jpeg", Size: int64(len(testutil.JPEGBytes)), Content: bytes.NewReader(testutil.JPEGBytes)})
	if err != nil {
		t.Fatal(err)
	}
	if resp.ObjectID != "obj-new" || setTo == nil || *setTo != "obj-new" {
		t.Fatalf("resp=%+v setTo=%v", resp, setTo)
	}
}

func TestSetAgentAvatar_RequiresAgentID(t *testing.T) {
	uc := set.NewUseCase(&testutil.MockObjectStorageService{}, &testutil.MockBucketRepository{}, existingAgents(), &testutil.MockAgentAvatarPointer{}, currentorganization.New("org-1"))
	if _, err := uc.Execute(context.Background(), set.Command{ContentType: "image/png", Size: int64(len(testutil.PNGBytes)), Content: bytes.NewReader(testutil.PNGBytes)}); err == nil {
		t.Fatal("expected error for missing agent id")
	}
}

// A PUT for an agent that does not exist must 404 (ErrAgentNotFound) and must
// not store any bytes, so a false success can never orphan an object.
func TestSetAgentAvatar_UnknownAgentReturnsNotFoundAndStoresNothing(t *testing.T) {
	agents := &testutil.MockOrgAgentRepository{
		GetByIDFn: func(_ context.Context, _ string) (*organization.Agent, error) { return nil, nil },
	}
	stored := false
	objects := &testutil.MockObjectStorageService{
		StoreFn: func(_ context.Context, _ interfaces.StoreObjectRequest) (storageobject.Object, error) {
			stored = true
			return storageobject.Object{ID: "should-not-happen"}, nil
		},
	}
	uc := set.NewUseCase(objects, &testutil.MockBucketRepository{}, agents, &testutil.MockAgentAvatarPointer{}, currentorganization.New("org-1"))
	_, err := uc.Execute(context.Background(), set.Command{AgentID: "ghost", ContentType: "image/png", Size: int64(len(testutil.PNGBytes)), Content: bytes.NewReader(testutil.PNGBytes)})
	if !errors.Is(err, organization.ErrAgentNotFound) {
		t.Fatalf("want ErrAgentNotFound, got %v", err)
	}
	if stored {
		t.Fatal("bytes were stored for a missing agent — orphan risk")
	}
}

// Bytes that lie about their Content-Type (a valid image/png header over
// non-image bytes) must be rejected before anything is stored.
func TestSetAgentAvatar_RejectsUndecodableBytes(t *testing.T) {
	stored := false
	objects := &testutil.MockObjectStorageService{
		StoreFn: func(_ context.Context, _ interfaces.StoreObjectRequest) (storageobject.Object, error) {
			stored = true
			return storageobject.Object{ID: "x"}, nil
		},
	}
	uc := set.NewUseCase(objects, &testutil.MockBucketRepository{}, existingAgents(), &testutil.MockAgentAvatarPointer{}, currentorganization.New("org-1"))
	_, err := uc.Execute(context.Background(), set.Command{AgentID: "agent-9", ContentType: "image/png", Size: 6, Content: bytes.NewReader([]byte("notpng"))})
	if !errors.Is(err, storageobject.ErrUndecodableImage) {
		t.Fatalf("want ErrUndecodableImage, got %v", err)
	}
	if stored {
		t.Fatal("undecodable bytes reached the store")
	}
}
