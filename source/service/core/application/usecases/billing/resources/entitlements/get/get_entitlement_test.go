package get_test

import (
	"context"
	"testing"

	"naokiagents/service/core/application/interfaces"
	getentitlement "naokiagents/service/core/application/usecases/billing/resources/entitlements/get"
	currentorganization "naokiagents/service/core/application/services/currentorganization"
	"naokiagents/service/core/domain/billing"
)

type fakeEntitlements struct {
	snap interfaces.EntitlementsSnapshot
	err  error
}

func (f fakeEntitlements) Snapshot(_ context.Context, organizationID string) (interfaces.EntitlementsSnapshot, error) {
	if organizationID != "org-1" {
		return interfaces.EntitlementsSnapshot{}, f.err
	}
	return f.snap, f.err
}
func (f fakeEntitlements) Check(context.Context, interfaces.EntitlementCheck) error { return nil }
func (f fakeEntitlements) CheckWithinQuota(context.Context, string) error           { return nil }

func TestExecute_ReturnsSnapshot(t *testing.T) {
	uc := getentitlement.NewUseCase(
		fakeEntitlements{snap: interfaces.EntitlementsSnapshot{Package: billing.Package{Code: "free"}}},
		currentorganization.New("org-1"),
	)
	resp, err := uc.Execute(context.Background(), getentitlement.Command{})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Snapshot.Package.Code != "free" {
		t.Fatalf("%+v", resp.Snapshot)
	}
}

func TestNewUseCase_PanicsWithoutDeps(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("expected panic")
		}
	}()
	getentitlement.NewUseCase(nil, currentorganization.New("org-1"))
}
