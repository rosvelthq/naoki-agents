package environmentreaper

import (
	"context"
	"errors"
	"reflect"
	"testing"
)

func TestSweepOnceDestroysExpiredAndReconcilesOnlyGone(t *testing.T) {
	var (
		destroyed []string
		marked    []string
	)
	reaper := New(
		func(context.Context) ([]EnvironmentCandidate, error) {
			return []EnvironmentCandidate{{ID: "expired", OrganizationID: "org-1"}}, nil
		},
		func(_ context.Context, _ string, environmentID string) error {
			destroyed = append(destroyed, environmentID)
			return nil
		},
		func(context.Context) ([]EnvironmentCandidate, error) {
			return []EnvironmentCandidate{
				{ID: "live", OrganizationID: "org-1"},
				{ID: "gone", OrganizationID: "org-2"},
			}, nil
		},
		func(_ context.Context, environmentID string) (bool, error) {
			return environmentID == "live", nil
		},
		func(_ context.Context, _ string, environmentID string) error {
			marked = append(marked, environmentID)
			return nil
		},
		Config{},
		nil,
		nil,
	)

	if err := reaper.sweepOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(destroyed, []string{"expired"}) {
		t.Fatalf("destroyed = %v", destroyed)
	}
	if !reflect.DeepEqual(marked, []string{"gone"}) {
		t.Fatalf("marked = %v", marked)
	}
}

func TestSweepOnceProviderFailureNeverMarksEnvironmentGone(t *testing.T) {
	marked := false
	reaper := New(
		nil,
		nil,
		func(context.Context) ([]EnvironmentCandidate, error) {
			return []EnvironmentCandidate{{ID: "unknown", OrganizationID: "org-1"}}, nil
		},
		func(context.Context, string) (bool, error) {
			return false, errors.New("provider unavailable")
		},
		func(context.Context, string, string) error {
			marked = true
			return nil
		},
		Config{},
		nil,
		nil,
	)

	if err := reaper.sweepOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	if marked {
		t.Fatal("provider failure must not be interpreted as missing infrastructure")
	}
}

func TestSweepOnceReconciliationIsOptional(t *testing.T) {
	reaper := New(nil, nil, nil, nil, nil, Config{}, nil, nil)
	if err := reaper.sweepOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
}

