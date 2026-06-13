package upsert_test

import (
	"context"
	"testing"

	"naokiagents/service/core/application/usecases/projects/resources/secrets/library/secretstest"
	"naokiagents/service/core/application/usecases/projects/resources/secrets/upsert"
)

func TestExecute_HappyPath(t *testing.T) {
	var got struct {
		projectID, name, ref, value string
	}
	vault := &secretstest.FakeVault{
		PutFn: func(_ context.Context, projectID, name, reference, value string) error {
			got.projectID = projectID
			got.name = name
			got.ref = reference
			got.value = value
			return nil
		},
	}
	uc := upsert.NewUseCase(&secretstest.FakeProjects{}, vault)

	if _, err := uc.Execute(context.Background(), upsert.Command{
		OrganizationID: "o", ProjectID: "p",
		Name: "GH_TOKEN", Reference: "secret://naoki/github-token", Value: "ghp_xxx",
	}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.projectID != "p" || got.name != "GH_TOKEN" || got.ref != "secret://naoki/github-token" || got.value != "ghp_xxx" {
		t.Fatalf("Put got %+v", got)
	}
}

func TestExecute_Validation(t *testing.T) {
	uc := upsert.NewUseCase(&secretstest.FakeProjects{}, &secretstest.FakeVault{})
	cases := []upsert.Command{
		{OrganizationID: "o", ProjectID: "p", Name: "1bad", Reference: "secret://x", Value: "v"},
		{OrganizationID: "o", ProjectID: "p", Name: "GOOD", Reference: "", Value: "v"},
		{OrganizationID: "o", ProjectID: "p", Name: "GOOD", Reference: "secret://x", Value: ""},
	}
	for i, c := range cases {
		if _, err := uc.Execute(context.Background(), c); err == nil {
			t.Errorf("case %d: expected error", i)
		}
	}
}
