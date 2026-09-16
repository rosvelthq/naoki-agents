package upsert_test

import (
	"context"
	"testing"

	"naokiagents/service/core/application/usecases/testutil"
	upsertactionbinding "naokiagents/service/core/application/usecases/tickets/resources/actionbindings/upsert"
	"naokiagents/service/core/domain/actionrun"
	"naokiagents/service/core/domain/project"
	"naokiagents/service/core/ports/output"
)

type fakeBindings struct {
	output.ActionBindingRepository
	last actionrun.Binding
}

func (f *fakeBindings) UpsertBinding(_ context.Context, b actionrun.Binding) (*actionrun.Binding, error) {
	f.last = b
	return &b, nil
}

func TestExecute_UpsertsKnownKind(t *testing.T) {
	projects := &testutil.MockProjectRepository{
		GetByIDFn: func(context.Context, string) (*project.Project, error) {
			return &project.Project{ID: "p-1"}, nil
		},
	}
	bindings := &fakeBindings{}
	uc := upsertactionbinding.NewUseCase(projects, bindings)
	resp, err := uc.Execute(context.Background(), upsertactionbinding.Command{
		ProjectID:  "p-1",
		ActionKind: string(actionrun.ActionKindSupabaseOnMerge),
		Enabled:    false,
	})
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if resp.Enabled || resp.ActionKind != string(actionrun.ActionKindSupabaseOnMerge) {
		t.Fatalf("unexpected resp %+v", resp)
	}
	if bindings.last.Enabled {
		t.Fatalf("binding not persisted disabled: %+v", bindings.last)
	}
}

func TestExecute_RejectsUnknownKind(t *testing.T) {
	projects := &testutil.MockProjectRepository{
		GetByIDFn: func(context.Context, string) (*project.Project, error) {
			return &project.Project{ID: "p-1"}, nil
		},
	}
	uc := upsertactionbinding.NewUseCase(projects, &fakeBindings{})
	if _, err := uc.Execute(context.Background(), upsertactionbinding.Command{
		ProjectID:  "p-1",
		ActionKind: "nope",
		Enabled:    true,
	}); err == nil {
		t.Fatal("expected unknown kind error")
	}
}
