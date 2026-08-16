package subscriptions

import (
	"context"
	"errors"
	"testing"

	billingseatsync "naokiagents/service/core/application/library/jobenqueue/billingseatsync"
	"naokiagents/service/core/domain/billing"
	"naokiagents/service/core/domain/job"
)

func TestQueueSeatSync_DisabledNoop(t *testing.T) {
	dispatch := &fakeDispatch{}
	pro := proPerSeat()
	subs := &fakeSubs{ensured: billing.Subscription{
		OrganizationID: "org-1", Package: pro, Status: billing.SubscriptionActive, SubscriptionRID: "sub_1",
	}}
	svc := newTestService(false, fakePlans{pkg: ptr(freePkg())}, subs, nil, nil, dispatch)
	if err := svc.QueueSeatSync(context.Background(), "org-1"); err != nil {
		t.Fatal(err)
	}
	if len(dispatch.reqs) != 0 {
		t.Fatalf("enqueued %d", len(dispatch.reqs))
	}
}

func TestQueueSeatSync_FlatNoop(t *testing.T) {
	dispatch := &fakeDispatch{}
	free := freePkg()
	subs := &fakeSubs{ensured: billing.Subscription{
		OrganizationID: "org-1", Package: free, Status: billing.SubscriptionActive, SubscriptionRID: "sub_1",
	}}
	svc := newTestService(true, fakePlans{pkg: &free}, subs, nil, nil, dispatch)
	if err := svc.QueueSeatSync(context.Background(), "org-1"); err != nil {
		t.Fatal(err)
	}
	if len(dispatch.reqs) != 0 {
		t.Fatal("flat plan should not enqueue")
	}
}

func TestQueueSeatSync_PerSeatEnqueues(t *testing.T) {
	dispatch := &fakeDispatch{}
	pro := proPerSeat()
	free := freePkg()
	subs := &fakeSubs{ensured: billing.Subscription{
		OrganizationID: "org-1", Package: pro, Status: billing.SubscriptionActive, SubscriptionRID: "sub_1",
	}}
	svc := newTestService(true, fakePlans{pkg: &free}, subs, nil, nil, dispatch)
	if err := svc.QueueSeatSync(context.Background(), "org-1"); err != nil {
		t.Fatal(err)
	}
	if len(dispatch.reqs) != 1 {
		t.Fatalf("enqueued %d", len(dispatch.reqs))
	}
	req := dispatch.reqs[0].(billingseatsync.JobRequest)
	if req.Kind() != job.KindBillingSeatSync || req.IdempotencyKey() != "billing:seatsync" || req.LockKey() != "billing:seatsync" {
		t.Fatalf("%+v", req)
	}
}

func TestQueueSeatSync_NoSubscriptionRID(t *testing.T) {
	dispatch := &fakeDispatch{}
	pro := proPerSeat()
	subs := &fakeSubs{ensured: billing.Subscription{OrganizationID: "org-1", Package: pro, Status: billing.SubscriptionActive}}
	svc := newTestService(true, fakePlans{pkg: ptr(freePkg())}, subs, nil, nil, dispatch)
	if err := svc.QueueSeatSync(context.Background(), "org-1"); err != nil {
		t.Fatal(err)
	}
	if len(dispatch.reqs) != 0 {
		t.Fatal("expected no enqueue")
	}
}

func TestQueueSeatSync_EnqueueFailure(t *testing.T) {
	dispatch := &fakeDispatch{err: errors.New("queue down")}
	pro := proPerSeat()
	subs := &fakeSubs{ensured: billing.Subscription{
		OrganizationID: "org-1", Package: pro, Status: billing.SubscriptionActive, SubscriptionRID: "sub_1",
	}}
	svc := newTestService(true, fakePlans{pkg: ptr(freePkg())}, subs, nil, nil, dispatch)
	if err := svc.QueueSeatSync(context.Background(), "org-1"); err == nil {
		t.Fatal("expected error")
	}
}
