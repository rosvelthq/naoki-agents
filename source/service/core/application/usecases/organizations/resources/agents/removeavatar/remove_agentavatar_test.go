package removeavatar_test

import (
	"context"
	"testing"

	currentorganization "naokiagents/service/core/application/services/currentorganization"
	remove "naokiagents/service/core/application/usecases/organizations/resources/agents/removeavatar"
	"naokiagents/service/core/application/usecases/testutil"
)

func TestRemoveAgentAvatar_ClearsAndDeletes(t *testing.T) {
	var cleared bool
	var deleted string
	ptr := &testutil.MockAgentAvatarPointer{
		GetFn: func(_ context.Context, _, _ string) (string, error) { return "obj-1", nil },
		SetFn: func(_ context.Context, _, _ string, id *string) error { cleared = id == nil; return nil },
	}
	objects := &testutil.MockObjectStorageService{
		RemoveFn: func(_ context.Context, id string) error { deleted = id; return nil },
	}
	uc := remove.NewUseCase(objects, ptr, currentorganization.New("org-1"))
	if _, err := uc.Execute(context.Background(), remove.Command{AgentID: "agent-9"}); err != nil {
		t.Fatal(err)
	}
	if !cleared || deleted != "obj-1" {
		t.Fatalf("cleared=%v deleted=%q", cleared, deleted)
	}
}
