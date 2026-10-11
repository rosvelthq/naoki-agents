package entitlements_test

import (
	"context"
	"errors"
	"testing"

	"naokiagents/service/core/application/services/billing/entitlements"
	"naokiagents/service/core/domain/billing"
)

func TestCheckWithinQuota_AllowsAtCap(t *testing.T) {
	svc := newEnabledService(t, 1)
	if err := svc.CheckWithinQuota(context.Background(), "org-1"); err != nil {
		t.Fatal(err)
	}
}

func TestCheckWithinQuota_RejectsOverCap(t *testing.T) {
	svc := newEnabledService(t, 2)
	err := svc.CheckWithinQuota(context.Background(), "org-1")
	var reached *billing.ErrLimitReached
	if !errors.As(err, &reached) {
		t.Fatalf("got %v", err)
	}
	if reached.Feature != billing.FeatureSeats || reached.Limit != 1 || reached.Current != 2 {
		t.Fatalf("%+v", reached)
	}
}

func TestCheckWithinQuota_DisabledAllows(t *testing.T) {
	svc := entitlements.NewService(false, "", nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
	if err := svc.CheckWithinQuota(context.Background(), "org-1"); err != nil {
		t.Fatal(err)
	}
}
