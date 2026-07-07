package list_test

import (
	"context"
	currentorganization "naokiagents/service/core/application/services/currentorganization"
	"testing"

	objectstorage "naokiagents/service/core/application/services/storage/objectstorage"
	"naokiagents/service/core/application/usecases/organizations/resources/members/list"
	"naokiagents/service/core/application/usecases/testutil"
	"naokiagents/service/core/domain/organization"
)

func TestExecute_ReturnsMembersWithEmails(t *testing.T) {
	orgs := &testutil.MockOrganizationRepository{
		ListMembersFn: func(_ context.Context, orgID string) ([]organization.Member, error) {
			if orgID != "org-1" {
				t.Fatalf("orgID = %q", orgID)
			}
			return []organization.Member{
				{OrganizationID: "org-1", AccountID: "a-1"},
			}, nil
		},
	}
	accts := &testutil.MockAccountRepository{
		GetEmailsByAccountIDsFn: func(_ context.Context, ids []string) (map[string]string, error) {
			if len(ids) != 1 || ids[0] != "a-1" {
				t.Fatalf("ids = %v", ids)
			}
			return map[string]string{"a-1": "alice@example.com"}, nil
		},
	}
	uc := list.NewUseCase(orgs, accts, &testutil.MockAccountAvatarPointer{}, objectstorage.NoopService{}, currentorganization.New("org-1"))
	resp, err := uc.Execute(context.Background(), list.Command{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(resp.Members) != 1 || resp.Members[0].Email != "alice@example.com" {
		t.Fatalf("members = %#v", resp.Members)
	}
	if len(resp.AvatarSignedURLs) != 0 {
		t.Fatalf("expected no avatar URLs without storage, got %#v", resp.AvatarSignedURLs)
	}
}

func TestExecute_EmbedsAvatarSignedURLs(t *testing.T) {
	orgs := &testutil.MockOrganizationRepository{
		ListMembersFn: func(_ context.Context, _ string) ([]organization.Member, error) {
			return []organization.Member{
				{ID: "m-1", OrganizationID: "org-1", AccountID: "a-1"}, // has avatar
				{ID: "m-2", OrganizationID: "org-1", AccountID: "a-2"}, // no avatar
			}, nil
		},
	}
	accts := &testutil.MockAccountRepository{
		GetEmailsByAccountIDsFn: func(_ context.Context, _ []string) (map[string]string, error) {
			return map[string]string{}, nil
		},
	}
	avatars := &testutil.MockAccountAvatarPointer{
		GetFn: func(_ context.Context, accountID string) (string, error) {
			if accountID == "a-1" {
				return "obj-1", nil
			}
			return "", nil
		},
	}
	images := &testutil.MockObjectStorageService{
		SignedURLFn: func(_ context.Context, objectID string) (string, error) {
			return "https://signed/" + objectID, nil
		},
	}
	uc := list.NewUseCase(orgs, accts, avatars, images, currentorganization.New("org-1"))
	resp, err := uc.Execute(context.Background(), list.Command{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got := resp.AvatarSignedURLs["m-1"]; got != "https://signed/obj-1" {
		t.Fatalf("m-1 avatar URL = %q", got)
	}
	if _, ok := resp.AvatarSignedURLs["m-2"]; ok {
		t.Fatalf("m-2 should have no avatar URL")
	}
}
