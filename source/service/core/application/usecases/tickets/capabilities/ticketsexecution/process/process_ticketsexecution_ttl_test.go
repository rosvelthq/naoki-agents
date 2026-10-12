package process

import (
	"context"
	"testing"
	"time"

	"naokiagents/service/core/application/usecases/testutil"
	domainenvironment "naokiagents/service/core/domain/environment"
	"naokiagents/service/core/domain/runtimesettings"
	"naokiagents/services/ecosystem"
)

type ttlSettingsRepo struct{ settings runtimesettings.Settings }

func (r ttlSettingsRepo) Get(context.Context, string) (runtimesettings.Settings, error) {
	return r.settings, nil
}
func (ttlSettingsRepo) Upsert(context.Context, string, runtimesettings.Settings) error { return nil }

func TestPreviewTTLUsesOrganizationOverrideOrExecutionDefault(t *testing.T) {
	minutes := 90
	for _, tc := range []struct {
		name     string
		settings runtimesettings.Settings
		want     time.Duration
	}{
		{name: "organization override", settings: runtimesettings.Settings{PreviewTTLMinutes: &minutes}, want: 90 * time.Minute},
		{name: "platform default", settings: runtimesettings.Settings{}, want: 24 * time.Hour},
	} {
		t.Run(tc.name, func(t *testing.T) {
			u := &UseCase{runtimeSettings: ttlSettingsRepo{settings: tc.settings}}
			got, err := u.previewTTL(context.Background(), "org-1")
			if err != nil || got != tc.want {
				t.Fatalf("ttl = %s, err = %v, want %s", got, err, tc.want)
			}
		})
	}
}

func TestExtendPreviewTTLRenewsProviderBeforeUpdatingRow(t *testing.T) {
	var order []string
	provider := &testutil.MockEcosystem{RenewFunc: func(_ context.Context, ref ecosystem.EcosystemRef, ttl time.Duration) error {
		order = append(order, "renew")
		if ref != "env-1" || ttl != 90*time.Minute {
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
	if err := u.extendPreviewTTL(context.Background(), &domainenvironment.Environment{ID: "env-1"}, 90*time.Minute); err != nil {
		t.Fatal(err)
	}
	if len(order) != 2 || order[0] != "renew" || order[1] != "update" {
		t.Fatalf("order = %v", order)
	}
}
