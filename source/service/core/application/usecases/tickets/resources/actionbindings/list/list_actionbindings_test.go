package list_test

import (
	"context"
	"testing"

	"naokiagents/service/core/application/usecases/testutil"
	listactionbindings "naokiagents/service/core/application/usecases/tickets/resources/actionbindings/list"
	"naokiagents/service/core/domain/actionrun"
	"naokiagents/service/core/domain/project"
	"naokiagents/service/core/ports/output"
)

type fakeBindings struct {
	output.ActionBindingRepository
	rows []actionrun.Binding
}

func (f *fakeBindings) ListBindingsByProject(context.Context, string) ([]actionrun.Binding, error) {
	return f.rows, nil
}

func TestExecute_MergesCatalogWithBindings(t *testing.T) {
	projects := &testutil.MockProjectRepository{
		GetByIDFn: func(context.Context, string) (*project.Project, error) {
			return &project.Project{ID: "p-1"}, nil
		},
	}
	bindings := &fakeBindings{rows: []actionrun.Binding{{
		ProjectID:  "p-1",
		ActionKind: actionrun.ActionKindSupabaseOnMerge,
		Enabled:    false,
	}}}
	uc := listactionbindings.NewUseCase(projects, bindings)
	resp, err := uc.Execute(context.Background(), listactionbindings.Command{ProjectID: "p-1"})
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if len(resp.Items) == 0 {
		t.Fatal("expected catalog items")
	}
	found := false
	for _, item := range resp.Items {
		if item.ActionKind == string(actionrun.ActionKindSupabaseOnMerge) {
			found = true
			if item.Enabled || !item.Bound {
				t.Fatalf("want disabled bound binding, got %+v", item)
			}
		}
	}
	if !found {
		t.Fatal("supabase_on_merge missing from catalog merge")
	}
}
