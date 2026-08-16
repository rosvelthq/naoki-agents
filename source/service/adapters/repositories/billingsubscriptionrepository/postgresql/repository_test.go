package postgresql_test

import (
	"context"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"

	repo "naokiagents/service/adapters/repositories/billingsubscriptionrepository/postgresql"
	"naokiagents/service/core/domain/billing"
	pg "naokiagents/service/infrastructure/postgresql"
)

const limitsJSON = `{"seats":1,"projects":1,"repositories":1,"tickets":50,"threads_per_ticket":3,"mcp_servers":2}`

func setup(t *testing.T) (*repo.Repository, sqlmock.Sqlmock, func()) {
	t.Helper()
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	return repo.NewRepository(pg.New(db)), mock, func() { db.Close() }
}

func subColumns() []string {
	return []string{
		"organization_id", "customer_rid", "subscription_rid", "status", "seats",
		"current_period_start", "current_period_end", "cancel_at_period_end",
		"provider_created_at", "synced_at",
		"id", "code", "interval", "billing_mode", "name", "description",
		"product_rid", "price_rid", "unit_amount_cents", "currency", "limits",
		"is_public", "active", "sort",
	}
}

func TestEnsureFree(t *testing.T) {
	r, mock, cleanup := setup(t)
	defer cleanup()
	mock.ExpectExec("INSERT INTO bil_subscriptions").
		WithArgs("org-1", "plan-free").
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectQuery("SELECT").
		WithArgs("org-1").
		WillReturnRows(sqlmock.NewRows(subColumns()).AddRow(
			"org-1", nil, nil, "ACTIVE", 1,
			nil, nil, false, nil, nil,
			"plan-free", "free", "month", "flat", "Free", "",
			nil, nil, 0, "usd", []byte(limitsJSON), true, true, 10,
		))
	sub, err := r.EnsureFree(context.Background(), "org-1", "plan-free")
	if err != nil {
		t.Fatal(err)
	}
	if sub.OrganizationID != "org-1" || sub.Package.Code != "free" {
		t.Fatalf("%+v", sub)
	}
}

func TestBindCheckout_BindsRemoteIDsWithoutSyncedAt(t *testing.T) {
	r, mock, cleanup := setup(t)
	defer cleanup()
	occurred := time.Date(2026, 8, 15, 12, 0, 0, 0, time.UTC)
	mock.ExpectExec("UPDATE bil_subscriptions").
		WithArgs("org-1", "cus_1", "sub_1").
		WillReturnResult(sqlmock.NewResult(0, 1))
	err := r.BindCheckout(context.Background(), billing.CheckoutState{
		EventRID: "evt_1", OccurredAt: occurred, OrganizationID: "org-1",
		CustomerRID: "cus_1", SubscriptionRID: "sub_1",
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestApplyProviderState_DeletedClearsSubscriptionRID(t *testing.T) {
	r, mock, cleanup := setup(t)
	defer cleanup()
	occurred := time.Date(2026, 8, 15, 12, 0, 0, 0, time.UTC)
	mock.ExpectExec("UPDATE bil_subscriptions").
		WithArgs("org-1", "plan-free", billing.SubscriptionCanceled, int64(2),
			occurred, occurred, false, occurred, nil).
		WillReturnResult(sqlmock.NewResult(0, 1))
	err := r.ApplyProviderState(context.Background(), billing.ProviderSubscriptionState{
		EventRID: "evt_2", OccurredAt: occurred, OrganizationID: "org-1",
		CustomerRID: "cus_1", SubscriptionRID: "sub_1", Deleted: true,
		Seats: 2, CurrentPeriodStart: occurred, CurrentPeriodEnd: occurred,
	}, billing.Package{ID: "plan-free"})
	if err != nil {
		t.Fatal(err)
	}
}

func TestBindCheckout_NoRow(t *testing.T) {
	r, mock, cleanup := setup(t)
	defer cleanup()
	occurred := time.Date(2026, 8, 15, 12, 0, 0, 0, time.UTC)
	mock.ExpectExec("UPDATE bil_subscriptions").
		WithArgs("org-1", "cus_1", "sub_1").
		WillReturnResult(sqlmock.NewResult(0, 0))
	err := r.BindCheckout(context.Background(), billing.CheckoutState{
		EventRID: "evt_1", OccurredAt: occurred, OrganizationID: "org-1",
		CustomerRID: "cus_1", SubscriptionRID: "sub_1",
	})
	if err == nil {
		t.Fatal("expected missing row")
	}
}

func TestApplyProviderState_StaleZeroRowsOK(t *testing.T) {
	r, mock, cleanup := setup(t)
	defer cleanup()
	occurred := time.Date(2026, 8, 15, 12, 0, 0, 0, time.UTC)
	mock.ExpectExec("UPDATE bil_subscriptions").
		WillReturnResult(sqlmock.NewResult(0, 0))
	err := r.ApplyProviderState(context.Background(), billing.ProviderSubscriptionState{
		EventRID: "evt_old", OccurredAt: occurred, OrganizationID: "org-1",
		CustomerRID: "cus_1", SubscriptionRID: "sub_1",
		Status: billing.SubscriptionActive, Seats: 1,
		CurrentPeriodStart: occurred, CurrentPeriodEnd: occurred.Add(time.Hour),
	}, billing.Package{ID: "plan-pro"})
	if err != nil {
		t.Fatal(err)
	}
}

func TestUpdateSeats(t *testing.T) {
	r, mock, cleanup := setup(t)
	defer cleanup()
	mock.ExpectExec("UPDATE bil_subscriptions").
		WithArgs("org-1", int64(3)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	if err := r.UpdateSeats(context.Background(), "org-1", 3); err != nil {
		t.Fatal(err)
	}
}

func TestUpdateSeats_NoRow(t *testing.T) {
	r, mock, cleanup := setup(t)
	defer cleanup()
	mock.ExpectExec("UPDATE bil_subscriptions").
		WithArgs("org-1", int64(3)).
		WillReturnResult(sqlmock.NewResult(0, 0))
	if err := r.UpdateSeats(context.Background(), "org-1", 3); err == nil {
		t.Fatal("expected missing row")
	}
}

func TestGetBySubscriptionRID(t *testing.T) {
	r, mock, cleanup := setup(t)
	defer cleanup()
	mock.ExpectQuery("SELECT").
		WithArgs("sub_1").
		WillReturnRows(sqlmock.NewRows(subColumns()).AddRow(
			"org-1", "cus_1", "sub_1", "ACTIVE", 1,
			nil, nil, false, nil, nil,
			"plan-pro", "pro", "month", "per_seat", "Pro", "",
			nil, "price_1", 9900, "usd", []byte(limitsJSON), true, true, 20,
		))
	sub, err := r.GetBySubscriptionRID(context.Background(), "sub_1")
	if err != nil {
		t.Fatal(err)
	}
	if sub == nil || sub.SubscriptionRID != "sub_1" {
		t.Fatalf("%+v", sub)
	}
}
