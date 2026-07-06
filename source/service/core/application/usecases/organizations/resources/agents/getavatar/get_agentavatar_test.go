package getavatar_test

import (
	"context"
	"testing"

	currentorganization "naokiagents/service/core/application/services/currentorganization"
	get "naokiagents/service/core/application/usecases/organizations/resources/agents/getavatar"
	"naokiagents/service/core/application/usecases/testutil"
)

func TestGetAgentAvatar_Signs(t *testing.T) {
	objects := &testutil.MockObjectStorageService{
		SignedURLFn: func(_ context.Context, id string) (string, error) { return "https://s/" + id, nil },
	}
	ptr := &testutil.MockAgentAvatarPointer{
		GetFn: func(_ context.Context, orgID, agentID string) (string, error) {
			if orgID != "org-1" || agentID != "agent-9" {
				t.Fatalf("scope: %s %s", orgID, agentID)
			}
			return "obj-1", nil
		},
	}
	uc := get.NewUseCase(objects, ptr, currentorganization.New("org-1"))
	resp, err := uc.Execute(context.Background(), get.Command{AgentID: "agent-9"})
	if err != nil {
		t.Fatal(err)
	}
	if !resp.HasAvatar || resp.SignedURL != "https://s/obj-1" {
		t.Fatalf("resp=%+v", resp)
	}
}
