package set_test

import (
	"context"
	"strings"
	"testing"

	"naokiagents/service/core/application/interfaces"
	currentorganization "naokiagents/service/core/application/services/currentorganization"
	set "naokiagents/service/core/application/usecases/organizations/resources/agentavatars/set"
	"naokiagents/service/core/application/usecases/testutil"
	"naokiagents/service/core/domain/storageobject"
)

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
	uc := set.NewUseCase(objects, buckets, ptr, currentorganization.New("org-1"))
	resp, err := uc.Execute(context.Background(), set.Command{ActorAccountID: "acc-1", AgentID: "agent-9", ContentType: "image/jpeg", Size: 10, Content: strings.NewReader("x")})
	if err != nil {
		t.Fatal(err)
	}
	if resp.ObjectID != "obj-new" || setTo == nil || *setTo != "obj-new" {
		t.Fatalf("resp=%+v setTo=%v", resp, setTo)
	}
}

func TestSetAgentAvatar_RequiresAgentID(t *testing.T) {
	uc := set.NewUseCase(&testutil.MockObjectStorageService{}, &testutil.MockBucketRepository{}, &testutil.MockAgentAvatarPointer{}, currentorganization.New("org-1"))
	if _, err := uc.Execute(context.Background(), set.Command{ContentType: "image/png", Size: 10, Content: strings.NewReader("x")}); err == nil {
		t.Fatal("expected error for missing agent id")
	}
}
