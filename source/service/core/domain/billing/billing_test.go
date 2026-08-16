package billing

import (
	"encoding/json"
	"errors"
	"testing"
)

func TestFeatureIsValid(t *testing.T) {
	for _, f := range AllFeatures() {
		if !f.IsValid() {
			t.Errorf("%q should be valid", f)
		}
	}
	if Feature("credits").IsValid() {
		t.Fatal("unknown feature must be invalid")
	}
}

func TestLimitedRejectsNegative(t *testing.T) {
	_, err := Limited(-1)
	if !errors.Is(err, ErrInvalidEntitlement) {
		t.Fatalf("err = %v", err)
	}
}

func TestLimitAllows(t *testing.T) {
	cap3, err := Limited(3)
	if err != nil {
		t.Fatal(err)
	}
	zero, err := Limited(0)
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name      string
		limit     Limit
		current   int64
		requested int64
		want      bool
	}{
		{"zero current requested 1 against 3", cap3, 0, 1, true},
		{"just below", cap3, 2, 1, true},
		{"at limit", cap3, 3, 1, false},
		{"over limit", cap3, 4, 1, false},
		{"zero cap", zero, 0, 1, false},
		{"zero cap zero request", zero, 0, 0, true},
		{"unlimited", Unlimited(), 1_000_000, 1, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.limit.Allows(tc.current, tc.requested); got != tc.want {
				t.Fatalf("Allows(%d,%d) = %v, want %v", tc.current, tc.requested, got, tc.want)
			}
		})
	}
}

func TestLimitJSON(t *testing.T) {
	var unlimited Limit
	if err := json.Unmarshal([]byte("null"), &unlimited); err != nil {
		t.Fatal(err)
	}
	if !unlimited.Unlimited {
		t.Fatal("null must be unlimited")
	}
	raw, err := json.Marshal(Unlimited())
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != "null" {
		t.Fatalf("marshal unlimited = %s", raw)
	}

	var zero Limit
	if err := json.Unmarshal([]byte("0"), &zero); err != nil {
		t.Fatal(err)
	}
	if zero.Unlimited || zero.Value != 0 {
		t.Fatalf("zero = %+v", zero)
	}

	var negative Limit
	if err := json.Unmarshal([]byte("-1"), &negative); err == nil || !errors.Is(err, ErrInvalidEntitlement) {
		t.Fatalf("negative err = %v", err)
	}
	if err := json.Unmarshal([]byte(`"x"`), &negative); err == nil || !errors.Is(err, ErrInvalidEntitlement) {
		t.Fatalf("string err = %v", err)
	}
}

func TestLimitsMerge(t *testing.T) {
	base := Limits{
		Seats:            mustLimited(t, 1),
		Projects:         mustLimited(t, 1),
		Repositories:     mustLimited(t, 1),
		Tickets:          mustLimited(t, 50),
		ThreadsPerTicket: mustLimited(t, 3),
		MCPServers:       mustLimited(t, 2),
	}
	merged, err := base.Merge(map[Feature]Limit{
		FeatureSeats:    Unlimited(),
		FeatureProjects: mustLimited(t, 0),
	})
	if err != nil {
		t.Fatal(err)
	}
	if !merged.Seats.Unlimited {
		t.Fatal("seats override should be unlimited")
	}
	if merged.Projects.Value != 0 || merged.Projects.Unlimited {
		t.Fatalf("projects = %+v", merged.Projects)
	}
	if merged.Tickets.Value != 50 {
		t.Fatalf("tickets should stay 50, got %d", merged.Tickets.Value)
	}

	if _, err := base.Merge(map[Feature]Limit{Feature("credits"): Unlimited()}); err == nil || !errors.Is(err, ErrInvalidEntitlement) {
		t.Fatalf("unknown feature err = %v", err)
	}
}

func TestLimitsJSONUnknownKey(t *testing.T) {
	var limits Limits
	err := json.Unmarshal([]byte(`{"seats":1,"credits":1}`), &limits)
	if err == nil || !errors.Is(err, ErrInvalidEntitlement) {
		t.Fatalf("err = %v", err)
	}
}

func TestPackageValidate(t *testing.T) {
	p := Package{Code: "pro", Interval: IntervalMonth, BillingMode: BillingModePerSeat}
	if err := p.Validate(); err != nil {
		t.Fatal(err)
	}
	p.Interval = "week"
	if err := p.Validate(); err == nil || !errors.Is(err, ErrInvalidEntitlement) {
		t.Fatalf("err = %v", err)
	}
}

func TestParseSubscriptionStatus(t *testing.T) {
	got, err := ParseSubscriptionStatus("active")
	if err != nil || got != SubscriptionActive {
		t.Fatalf("got %q err=%v", got, err)
	}
	if _, err := ParseSubscriptionStatus("unpaid"); err == nil || !errors.Is(err, ErrUnknownProviderStatus) {
		t.Fatalf("unknown status err = %v", err)
	}
}

func TestPaidEffectiveFallback(t *testing.T) {
	free := Package{Code: DefaultPlanCode, Interval: IntervalMonth}
	pro := Package{Code: "pro", Interval: IntervalMonth}
	sub := Subscription{Status: SubscriptionActive, Package: pro}
	if got := sub.EffectivePackage(free); got.Code != "pro" {
		t.Fatalf("active = %s", got.Code)
	}
	sub.Status = SubscriptionCanceled
	if got := sub.EffectivePackage(free); got.Code != DefaultPlanCode {
		t.Fatalf("canceled = %s", got.Code)
	}
	if SubscriptionPastDue.IsPaidEffective() || SubscriptionIncomplete.IsPaidEffective() || SubscriptionPaused.IsPaidEffective() {
		t.Fatal("non-active statuses must fall back to Free")
	}
}

func TestErrLimitReached(t *testing.T) {
	err := LimitReached(FeatureProjects, 1, 1)
	var reached *ErrLimitReached
	if !errors.As(err, &reached) {
		t.Fatal("expected ErrLimitReached")
	}
	if reached.Feature != FeatureProjects || reached.Limit != 1 || reached.Current != 1 {
		t.Fatalf("%+v", reached)
	}
}

func mustLimited(t *testing.T, v int64) Limit {
	t.Helper()
	l, err := Limited(v)
	if err != nil {
		t.Fatal(err)
	}
	return l
}
