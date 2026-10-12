package update_test

import (
	"context"
	"errors"
	"testing"

	updatesettings "naokiagents/service/core/application/usecases/organizations/resources/runtimesettings/update"
	"naokiagents/service/core/domain/runtimesettings"
)

type repo struct{ saved *runtimesettings.Settings }

func (r *repo) Get(context.Context, string) (runtimesettings.Settings, error) {
	return runtimesettings.Settings{}, nil
}
func (r *repo) Upsert(_ context.Context, _ string, settings runtimesettings.Settings) error {
	r.saved = &settings
	return nil
}

func TestExecuteValidatesPreviewTTL(t *testing.T) {
	for _, tc := range []struct {
		name    string
		minutes *int
		valid   bool
	}{
		{name: "14", minutes: ptr(14)},
		{name: "15", minutes: ptr(15), valid: true},
		{name: "1440", minutes: ptr(1440), valid: true},
		{name: "1441", minutes: ptr(1441)},
		{name: "null", minutes: nil, valid: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := &repo{}
			resp, err := updatesettings.NewUseCase(r).Execute(context.Background(), updatesettings.Command{
				OrganizationID: "org-1", PreviewTTLMinutes: tc.minutes,
			})
			if tc.valid {
				if err != nil || r.saved == nil {
					t.Fatalf("err = %v, saved = %v", err, r.saved)
				}
				if !equalPtr(resp.PreviewTTLMinutes, tc.minutes) {
					t.Fatalf("response ttl = %v, want %v", resp.PreviewTTLMinutes, tc.minutes)
				}
				return
			}
			if !errors.Is(err, runtimesettings.ErrInvalid) || r.saved != nil {
				t.Fatalf("err = %v, saved = %v", err, r.saved)
			}
		})
	}
}

func ptr(value int) *int { return &value }

func equalPtr(a, b *int) bool {
	return a == nil && b == nil || a != nil && b != nil && *a == *b
}
