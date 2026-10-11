//go:build integration

package llmexchangetrace

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"naokiagents/service/presentation/service/e2e/internal/integration"
)

func newServer(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(integration.Mux(t))
	t.Cleanup(srv.Close)
	return srv
}

// assertRowGone reads the table directly. Going through the reader would only
// prove the row is hidden, which is what the expiry filter does anyway; the
// claim under test is that it is no longer stored.
func assertRowGone(t *testing.T, orgID, threadID string) {
	t.Helper()
	deps := integration.Dependencies(t)
	var n int
	err := deps.DB.QueryRowContext(context.Background(),
		`SELECT count(*) FROM orc_llm_exchanges WHERE organization_id = $1::uuid AND thread_id = $2`,
		orgID, threadID).Scan(&n)
	if err != nil {
		t.Fatalf("count exchanges: %v", err)
	}
	if n != 0 {
		t.Fatalf("%d exchange row(s) survived the sweep", n)
	}
}

func countThreadRows(t *testing.T, orgID, threadID string) int {
	t.Helper()
	deps := integration.Dependencies(t)
	var n int
	err := deps.DB.QueryRowContext(context.Background(),
		`SELECT count(*) FROM orc_llm_exchanges WHERE organization_id = $1::uuid AND thread_id = $2`,
		orgID, threadID).Scan(&n)
	if err != nil {
		t.Fatalf("count exchanges: %v", err)
	}
	return n
}

func deleteThreadRows(t *testing.T, orgID, threadID string) {
	t.Helper()
	deps := integration.Dependencies(t)
	if _, err := deps.DB.ExecContext(context.Background(),
		`DELETE FROM orc_llm_exchanges WHERE organization_id = $1::uuid AND thread_id = $2`,
		orgID, threadID); err != nil {
		t.Fatalf("clean up exchanges: %v", err)
	}
}

var _ = http.MethodPost
