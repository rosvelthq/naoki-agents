package billingseatsync_test

import (
	"context"
	"errors"
	"testing"

	"naokiagents/service/adapters/workers/billingseatsync"
	applyseatsync "naokiagents/service/core/application/usecases/billing/capabilities/seatsync/apply"
	"naokiagents/service/core/domain/billing"
	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/ports/output"
)

func TestHandle_SyncsSeats(t *testing.T) {
	subs := &fakeSubs{}
	h := billingseatsync.New(applyseatsync.NewUseCase(subs))
	res, err := h.Handle(context.Background(), job.Job{Payload: []byte(`{"organization_id":"org-1"}`)})
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != job.LogStatusSucceeded || subs.orgID != "org-1" {
		t.Fatalf("%+v org=%s", res, subs.orgID)
	}
}

func TestHandle_ProviderErrorIsCrashClass(t *testing.T) {
	subs := &fakeSubs{err: output.ErrInfrastructure}
	h := billingseatsync.New(applyseatsync.NewUseCase(subs))
	_, err := h.Handle(context.Background(), job.Job{Payload: []byte(`{"organization_id":"org-1"}`)})
	if !errors.Is(err, output.ErrInfrastructure) {
		t.Fatalf("err = %v", err)
	}
}

func TestHandle_BadPayload(t *testing.T) {
	h := billingseatsync.New(applyseatsync.NewUseCase(&fakeSubs{}))
	res, err := h.Handle(context.Background(), job.Job{Payload: []byte(`{`)})
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != job.LogStatusUnworkable {
		t.Fatalf("%+v", res)
	}
}

type fakeSubs struct {
	orgID string
	err   error
}

func (f *fakeSubs) EnsureForOrganization(context.Context, string) (billing.Subscription, error) {
	return billing.Subscription{}, nil
}
func (f *fakeSubs) ApplyCheckoutState(context.Context, billing.CheckoutState) error { return nil }
func (f *fakeSubs) ApplyProviderState(context.Context, billing.ProviderSubscriptionState) error {
	return nil
}
func (f *fakeSubs) QueueSeatSync(context.Context, string) error { return nil }
func (f *fakeSubs) SyncSeats(_ context.Context, organizationID string) error {
	f.orgID = organizationID
	return f.err
}
