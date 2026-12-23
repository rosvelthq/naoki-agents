package get_test

import (
	"context"
	"testing"

	getsettings "naokiagents/service/core/application/usecases/organizations/resources/runtimesettings/get"
	"naokiagents/service/core/domain/runtimesettings"
)

type repo struct{ settings runtimesettings.Settings }

func (r *repo) Get(context.Context, string) (runtimesettings.Settings, error)  { return r.settings, nil }
func (r *repo) Upsert(context.Context, string, runtimesettings.Settings) error { return nil }

func TestExecuteReturnsSettings(t *testing.T) {
	minutes := 60
	resp, err := getsettings.NewUseCase(&repo{settings: runtimesettings.Settings{PreviewTTLMinutes: &minutes}}).
		Execute(context.Background(), getsettings.Command{OrganizationID: "org-1"})
	if err != nil {
		t.Fatal(err)
	}
	if resp.PreviewTTLMinutes == nil || *resp.PreviewTTLMinutes != 60 {
		t.Fatalf("preview ttl = %v", resp.PreviewTTLMinutes)
	}
}
