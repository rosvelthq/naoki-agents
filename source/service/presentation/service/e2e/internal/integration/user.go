//go:build integration

package integration

import (
	"fmt"
	"testing"
	"time"

	"naokiagents/service/presentation/service/e2e/internal/httpclient"
)

// MustOrgID returns the organization id where the account is administrator (signup path).
func MustOrgID(t *testing.T, accountID string) string {
	t.Helper()
	deps := Dependencies(t)
	orgID, err := OrganizationIDForAccount(t, deps.DB, accountID)
	if err != nil {
		t.Fatal(err)
	}
	return orgID
}

// SignupNewUser registers a unique user and returns the session plus organization id (admin org from signup).
// For cross-org scenarios, call SignupNewUser a second time; each signup yields a distinct org.
func SignupNewUser(t *testing.T, baseURL, suffix string) (httpclient.Session, string) {
	t.Helper()
	email := fmt.Sprintf("integration-%s-%d@example.com", suffix, time.Now().UnixNano())
	s := httpclient.SignupUser(t, baseURL, email, httpclient.IntegrationTestPassword)
	orgID := MustOrgID(t, s.UserID)
	return s, orgID
}
