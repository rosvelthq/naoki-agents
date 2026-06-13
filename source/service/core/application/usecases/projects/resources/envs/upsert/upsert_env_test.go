package upsert_test

import (
	"context"
	"testing"

	"naokiagents/service/core/application/usecases/projects/resources/envs/library/envstest"
	"naokiagents/service/core/application/usecases/projects/resources/envs/upsert"
	"naokiagents/service/core/domain/projectenv"
)

func TestExecute_HappyPath(t *testing.T) {
	var got projectenv.Env
	envs := &envstest.FakeEnvs{
		UpsertFn: func(_ context.Context, e projectenv.Env) error { got = e; return nil },
	}
	uc := upsert.NewUseCase(&envstest.FakeProjects{}, envs)

	resp, err := uc.Execute(context.Background(), upsert.Command{
		OrganizationID: "o", ProjectID: "p", Name: "FOO_BAR", Value: "v",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.Name != "FOO_BAR" || got.Value != "v" || got.ProjectID != "p" {
		t.Fatalf("upsert got %+v", got)
	}
	if resp.Name != "FOO_BAR" || resp.Value != "v" {
		t.Fatalf("unexpected response: %+v", resp)
	}
}

func TestExecute_RejectsBadNames(t *testing.T) {
	uc := upsert.NewUseCase(&envstest.FakeProjects{}, &envstest.FakeEnvs{})
	for _, bad := range []string{"", "1FOO", "foo-bar", "foo bar", "FOO=BAR"} {
		if _, err := uc.Execute(context.Background(), upsert.Command{
			OrganizationID: "o", ProjectID: "p", Name: bad, Value: "v",
		}); err == nil {
			t.Errorf("expected error for name %q", bad)
		}
	}
}
