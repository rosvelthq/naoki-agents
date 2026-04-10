package organization_test

import (
	"testing"

	"naokiagents/service/core/domain/organization"
)

func TestOrganization_Struct(t *testing.T) {
	o := organization.Organization{
		ID:                   "org-1",
		Name:                 "Acme Corp",
		AdministratorAccount: "a-1",
	}
	if o.ID != "org-1" {
		t.Errorf("ID = %q, want %q", o.ID, "org-1")
	}
	if o.Name != "Acme Corp" {
		t.Errorf("Name = %q, want %q", o.Name, "Acme Corp")
	}
	if o.AdministratorAccount != "a-1" {
		t.Errorf("AdministratorAccount = %q, want %q", o.AdministratorAccount, "a-1")
	}
}

func TestOrganization_ZeroValue(t *testing.T) {
	var o organization.Organization
	if o.ID != "" {
		t.Errorf("zero-value ID = %q, want empty", o.ID)
	}
	if o.Name != "" {
		t.Errorf("zero-value Name = %q, want empty", o.Name)
	}
	if o.AdministratorAccount != "" {
		t.Errorf("zero-value AdministratorAccount = %q, want empty", o.AdministratorAccount)
	}
}
