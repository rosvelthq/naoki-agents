package sessionagent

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

func TestPreviewTTLUsesOrganizationOverrideOrSessionDefault(t *testing.T) {
	minutes := 30
	for _, tc := range []struct {
		name     string
		settings runtimesettings.Settings
		want     time.Duration
	}{
		{name: "organization override", settings: runtimesettings.Settings{PreviewTTLMinutes: &minutes}, want: 30 * time.Minute},
		{name: "platform default", settings: runtimesettings.Settings{}, want: 6 * time.Hour},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := &service{envTTL: 6 * time.Hour, runtimeSettings: ttlSettingsRepo{settings: tc.settings}}
			got, err := s.previewTTL(context.Background(), "org-1")
			if err != nil || got != tc.want {
				t.Fatalf("ttl = %s, err = %v, want %s", got, err, tc.want)
			}
		})
	}
}
