package list_test

import (
	"context"
	"testing"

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
	uc := list.NewUseCase(repo)
	resp, err := uc.Execute(context.Background(), list.Command{})
	if err != nil || len(resp.Agents) != 1 {
		t.Fatalf("resp=%+v err=%v", resp, err)
	}
}
