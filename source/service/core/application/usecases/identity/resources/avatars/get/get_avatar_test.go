package get_test

import (
	"context"
	"testing"

	get "naokiagents/service/core/application/usecases/identity/resources/avatars/get"
	"naokiagents/service/core/application/usecases/testutil"
)

func TestGet_NoAvatar(t *testing.T) {
	uc := get.NewUseCase(&testutil.MockObjectStorageService{}, &testutil.MockAccountAvatarPointer{})
	resp, err := uc.Execute(context.Background(), get.Command{AccountID: "acc-1"})
	if err != nil {
		t.Fatal(err)
	}
	if resp.HasAvatar {
		t.Fatal("expected no avatar")
	}
}

func TestGet_SignsExisting(t *testing.T) {
	objects := &testutil.MockObjectStorageService{
		SignedURLFn: func(_ context.Context, id string) (string, error) { return "https://signed/" + id, nil },
	}
	ptr := &testutil.MockAccountAvatarPointer{
		GetFn: func(_ context.Context, _ string) (string, error) { return "obj-1", nil },
	}
	uc := get.NewUseCase(objects, ptr)
	resp, err := uc.Execute(context.Background(), get.Command{AccountID: "acc-1"})
	if err != nil {
		t.Fatal(err)
	}
	if !resp.HasAvatar || resp.SignedURL != "https://signed/obj-1" {
		t.Fatalf("bad response: %+v", resp)
	}
}
