package list_test

import (
	"context"
	"testing"

	listplans "naokiagents/service/core/application/usecases/billing/resources/plans/list"
	"naokiagents/service/core/domain/billing"
)

type fakePlans struct {
	plans []billing.Package
	err   error
}

func (f fakePlans) ListPublicActive(context.Context) ([]billing.Package, error) {
	return f.plans, f.err
}
func (f fakePlans) GetByID(context.Context, string) (*billing.Package, error) { return nil, nil }
func (f fakePlans) GetByCodeAndInterval(context.Context, string, billing.Interval) (*billing.Package, error) {
	return nil, nil
}
func (f fakePlans) GetByPriceRID(context.Context, string) (*billing.Package, error) { return nil, nil }

func TestExecute_ReturnsPublicPlans(t *testing.T) {
	uc := listplans.NewUseCase(fakePlans{plans: []billing.Package{{Code: "free", Interval: billing.IntervalMonth}}})
	resp, err := uc.Execute(context.Background(), listplans.Command{})
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.Plans) != 1 || resp.Plans[0].Code != "free" {
		t.Fatalf("%+v", resp.Plans)
	}
}

func TestNewUseCase_PanicsWithoutRepo(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("expected panic")
		}
	}()
	listplans.NewUseCase(nil)
}
