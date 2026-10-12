package process

import (
	"context"
	"testing"
	"time"

	environmentlifecycle "naokiagents/service/core/application/services/environments/environmentlifecycle"
	"naokiagents/service/core/application/usecases/testutil"
	domainenvironment "naokiagents/service/core/domain/environment"
	"naokiagents/services/ecosystem"
)

func TestExtendAgenticIdleRenewsProviderBeforeUpdatingRow(t *testing.T) {
	var order []string
	provider := &testutil.MockEcosystem{RenewFunc: func(_ context.Context, ref ecosystem.EcosystemRef, ttl time.Duration) error {
		order = append(order, "renew")
		if ref != "env-1" || ttl != environmentlifecycle.AgenticIdleTTL {
			t.Fatalf("renew = %q %s", ref, ttl)
		}
		return nil
	}}
	repo := &testutil.MockEnvironmentRepository{UpdateFn: func(_ context.Context, row domainenvironment.Environment) error {
		order = append(order, "update")
		if row.ExpiresAt == nil {
			t.Fatal("updated row has no expires_at")
		}
		return nil
	}}
	u := &UseCase{ecosystems: provider, environments: repo}
	if err := u.extendAgenticIdle(context.Background(), &domainenvironment.Environment{ID: "env-1"}); err != nil {
		t.Fatal(err)
	}
	if len(order) != 2 || order[0] != "renew" || order[1] != "update" {
		t.Fatalf("order = %v", order)
	}
}
