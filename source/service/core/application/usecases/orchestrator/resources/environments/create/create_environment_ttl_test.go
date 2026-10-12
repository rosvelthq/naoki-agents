package create

import (
	"context"
	"testing"
	"time"

	"naokiagents/service/core/domain/runtimesettings"
)

type ttlSettingsRepo struct{ settings runtimesettings.Settings }

func (r ttlSettingsRepo) Get(context.Context, string) (runtimesettings.Settings, error) {
	return r.settings, nil
}
func (ttlSettingsRepo) Upsert(context.Context, string, runtimesettings.Settings) error { return nil }

func TestPreviewTTLUsesOrganizationOverrideOrAPIDefault(t *testing.T) {
	minutes := 60
	for _, tc := range []struct {
		name     string
		settings runtimesettings.Settings
		want     time.Duration
	}{
		{name: "organization override", settings: runtimesettings.Settings{PreviewTTLMinutes: &minutes}, want: time.Hour},
		{name: "platform default", settings: runtimesettings.Settings{}, want: 18 * time.Hour},
	} {
		t.Run(tc.name, func(t *testing.T) {
			u := &UseCase{cfg: Config{TTL: 18 * time.Hour}, runtimeSettings: ttlSettingsRepo{settings: tc.settings}}
			got, err := u.previewTTL(context.Background(), "org-1")
			if err != nil || got != tc.want {
				t.Fatalf("ttl = %s, err = %v, want %s", got, err, tc.want)
			}
		})
	}
}
