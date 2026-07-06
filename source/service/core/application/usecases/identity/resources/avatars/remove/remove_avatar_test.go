package remove_test

import (
	"context"
	"testing"

	remove "naokiagents/service/core/application/usecases/identity/resources/avatars/remove"
	"naokiagents/service/core/application/usecases/testutil"
)

func TestRemove_ClearsAndDeletes(t *testing.T) {
	var cleared bool
	var deleted string
	ptr := &testutil.MockAccountAvatarPointer{
		GetFn: func(_ context.Context, _ string) (string, error) { return "obj-1", nil },
		SetFn: func(_ context.Context, _ string, id *string) error {
			if id == nil {
				cleared = true
			}
			return nil
		},
	}
	objects := &testutil.MockObjectStorageService{
		RemoveFn: func(_ context.Context, id string) error { deleted = id; return nil },
	}
	uc := remove.NewUseCase(objects, ptr)
	if _, err := uc.Execute(context.Background(), remove.Command{AccountID: "acc-1"}); err != nil {
		t.Fatal(err)
	}
	if !cleared || deleted != "obj-1" {
		t.Fatalf("cleared=%v deleted=%q", cleared, deleted)
	}
}

func TestRemove_NoopWhenAbsent(t *testing.T) {
	uc := remove.NewUseCase(&testutil.MockObjectStorageService{}, &testutil.MockAccountAvatarPointer{})
	if _, err := uc.Execute(context.Background(), remove.Command{AccountID: "acc-1"}); err != nil {
		t.Fatal(err)
	}
}
