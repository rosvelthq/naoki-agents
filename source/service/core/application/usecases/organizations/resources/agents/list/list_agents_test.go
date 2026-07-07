package list_test

import (
	"context"
	"testing"

	currentorganization "naokiagents/service/core/application/services/currentorganization"
	objectstorage "naokiagents/service/core/application/services/storage/objectstorage"
	"naokiagents/service/core/application/usecases/organizations/resources/agents/list"
	"naokiagents/service/core/application/usecases/testutil"
	"naokiagents/service/core/domain/organization"
)

func TestExecute_ListAgents(t *testing.T) {
	repo := &testutil.MockOrgAgentRepository{
		ListByOrganizationFn: func(_ context.Context) ([]organization.Agent, error) {
			return []organization.Agent{{ID: "a1", OrganizationID: "org-1", Name: "Bot"}}, nil
		},
	}
	uc := list.NewUseCase(repo, &testutil.MockAgentAvatarPointer{}, objectstorage.NoopService{}, currentorganization.New("org-1"))
	resp, err := uc.Execute(context.Background(), list.Command{})
	if err != nil || len(resp.Agents) != 1 {
		t.Fatalf("resp=%+v err=%v", resp, err)
	}
	if len(resp.AvatarSignedURLs) != 0 {
		t.Fatalf("expected no avatar URLs without storage, got %#v", resp.AvatarSignedURLs)
	}
}

func TestExecute_EmbedsAvatarSignedURLs(t *testing.T) {
	repo := &testutil.MockOrgAgentRepository{
		ListByOrganizationFn: func(_ context.Context) ([]organization.Agent, error) {
			return []organization.Agent{
				{ID: "a1", OrganizationID: "org-1", Name: "Bot"},   // has avatar
				{ID: "a2", OrganizationID: "org-1", Name: "NoPic"}, // no avatar
			}, nil
		},
	}
	avatars := &testutil.MockAgentAvatarPointer{
		GetFn: func(_ context.Context, orgID, agentID string) (string, error) {
			if orgID != "org-1" {
				t.Fatalf("orgID = %q", orgID)
			}
			if agentID == "a1" {
				return "obj-a1", nil
			}
			return "", nil
		},
	}
	images := &testutil.MockObjectStorageService{
		SignedURLFn: func(_ context.Context, objectID string) (string, error) {
			return "https://signed/" + objectID, nil
		},
	}
	uc := list.NewUseCase(repo, avatars, images, currentorganization.New("org-1"))
	resp, err := uc.Execute(context.Background(), list.Command{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got := resp.AvatarSignedURLs["a1"]; got != "https://signed/obj-a1" {
		t.Fatalf("a1 avatar URL = %q", got)
	}
	if _, ok := resp.AvatarSignedURLs["a2"]; ok {
		t.Fatalf("a2 should have no avatar URL")
	}
}
