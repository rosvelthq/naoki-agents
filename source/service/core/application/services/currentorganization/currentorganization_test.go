package currentorganization_test

import (
	"testing"

	currentorganization "naokiagents/service/core/application/services/currentorganization"
)

func TestNew_ID(t *testing.T) {
	t.Parallel()
	org := currentorganization.New("org-1")
	if org.ID() != "org-1" {
		t.Fatalf("ID() = %q, want org-1", org.ID())
	}
}

func TestNew_EmptyID(t *testing.T) {
	t.Parallel()
	org := currentorganization.New("")
	if org.ID() != "" {
		t.Fatalf("ID() = %q, want empty", org.ID())
	}
}

func TestScopeContext_SetOrganizationID(t *testing.T) {
	t.Parallel()
	ctx := currentorganization.NewScopeContext()
	ctx.SetOrganizationID("org-1")
	if ctx.OrganizationID() != "org-1" {
		t.Fatalf("OrganizationID() = %q, want org-1", ctx.OrganizationID())
	}
}

func TestScopeContext_SetOrganizationID_twicePanics(t *testing.T) {
	t.Parallel()
	ctx := currentorganization.NewScopeContext()
	ctx.SetOrganizationID("org-1")
	defer func() {
		if recover() == nil {
			t.Fatal("expected panic on second SetOrganizationID")
		}
	}()
	ctx.SetOrganizationID("org-2")
}

func TestFromScopeContext_ID(t *testing.T) {
	t.Parallel()
	ctx := currentorganization.NewScopeContext()
	ctx.SetOrganizationID("org-1")
	org := currentorganization.FromScopeContext(ctx)
	if org.ID() != "org-1" {
		t.Fatalf("ID() = %q, want org-1", org.ID())
	}
}
