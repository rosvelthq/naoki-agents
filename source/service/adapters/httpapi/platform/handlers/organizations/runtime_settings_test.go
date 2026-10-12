package organizations

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	getsettings "naokiagents/service/core/application/usecases/organizations/resources/runtimesettings/get"
	updatesettings "naokiagents/service/core/application/usecases/organizations/resources/runtimesettings/update"
	"naokiagents/service/core/domain/runtimesettings"
	"naokiagents/service/core/ports/input"
)

type runtimeSettingsRepo struct {
	settings runtimesettings.Settings
	saved    *runtimesettings.Settings
}

func (r *runtimeSettingsRepo) Get(context.Context, string) (runtimesettings.Settings, error) {
	return r.settings, nil
}

func (r *runtimeSettingsRepo) Upsert(_ context.Context, _ string, settings runtimesettings.Settings) error {
	r.saved = &settings
	return nil
}

func TestRuntimeSettingsHandlers(t *testing.T) {
	repo := &runtimeSettingsRepo{}
	h := NewHandler(nil, nil).WithRuntimeSettings(getsettings.NewUseCase(repo), updatesettings.NewUseCase(repo))

	t.Run("get returns null platform default", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/v1/organization-settings", nil)
		req = req.WithContext(input.WithContextOrganizationID(req.Context(), "org-1"))
		rec := httptest.NewRecorder()
		h.GetRuntimeSettings(rec, req)
		if rec.Code != http.StatusOK || rec.Body.String() != "{\"preview_ttl_minutes\":null}\n" {
			t.Fatalf("status = %d, body = %q", rec.Code, rec.Body.String())
		}
	})

	t.Run("patch rejects out of range", func(t *testing.T) {
		repo.saved = nil
		req := httptest.NewRequest(http.MethodPatch, "/v1/organization-settings", strings.NewReader(`{"preview_ttl_minutes":14}`))
		req = req.WithContext(input.WithContextOrganizationID(req.Context(), "org-1"))
		rec := httptest.NewRecorder()
		h.UpdateRuntimeSettings(rec, req)
		if rec.Code != http.StatusBadRequest || repo.saved != nil {
			t.Fatalf("status = %d, saved = %v, body = %q", rec.Code, repo.saved, rec.Body.String())
		}
	})

	t.Run("patch null restores platform default", func(t *testing.T) {
		repo.saved = nil
		req := httptest.NewRequest(http.MethodPatch, "/v1/organization-settings", strings.NewReader(`{"preview_ttl_minutes":null}`))
		req = req.WithContext(input.WithContextOrganizationID(req.Context(), "org-1"))
		rec := httptest.NewRecorder()
		h.UpdateRuntimeSettings(rec, req)
		if rec.Code != http.StatusOK || repo.saved == nil || repo.saved.PreviewTTLMinutes != nil {
			t.Fatalf("status = %d, saved = %v, body = %q", rec.Code, repo.saved, rec.Body.String())
		}
	})
}
