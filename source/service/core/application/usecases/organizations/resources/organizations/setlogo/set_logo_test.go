package setlogo_test

import (
	"bytes"
	"context"
	"testing"

	"naokiagents/service/core/application/interfaces"
	currentorganization "naokiagents/service/core/application/services/currentorganization"
	set "naokiagents/service/core/application/usecases/organizations/resources/organizations/setlogo"
	"naokiagents/service/core/application/usecases/testutil"
	"naokiagents/service/core/domain/storageobject"
)

func TestSetLogo_StoresInOrgBucket(t *testing.T) {
	buckets := &testutil.MockBucketRepository{
		GetByOrganizationFn: func(_ context.Context, orgID string) (storageobject.Bucket, error) {
			return storageobject.Bucket{ID: "b1", ScopeKind: storageobject.ScopeOrganization, OrganizationID: orgID, StorageName: storageobject.OrganizationStorageName(orgID)}, nil
		},
	}
	var setTo *string
	objects := &testutil.MockObjectStorageService{
		StoreFn: func(_ context.Context, req interfaces.StoreObjectRequest) (storageobject.Object, error) {
			if req.KeyPrefix != "logo" || req.OrganizationID != "org-1" {
				t.Fatalf("bad req: %+v", req)
			}
			return storageobject.Object{ID: "obj-new"}, nil
		},
	}
	ptr := &testutil.MockOrganizationLogoPointer{
		SetFn: func(_ context.Context, _ string, id *string) error { setTo = id; return nil },
	}
	uc := set.NewUseCase(objects, buckets, ptr, currentorganization.New("org-1"))
	resp, err := uc.Execute(context.Background(), set.Command{ActorAccountID: "acc-1", ContentType: "image/webp", Size: int64(len(testutil.WebPBytes)), Content: bytes.NewReader(testutil.WebPBytes)})
	if err != nil {
		t.Fatal(err)
	}
	if resp.ObjectID != "obj-new" || setTo == nil || *setTo != "obj-new" {
		t.Fatalf("resp=%+v setTo=%v", resp, setTo)
	}
}
