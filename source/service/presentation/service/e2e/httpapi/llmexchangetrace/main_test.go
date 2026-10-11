//go:build integration

package llmexchangetrace

import (
	"os"
	"testing"

	"naokiagents/service/presentation/service/e2e/internal/integration"
)

// Tracing is a boot-time gate, and the harness bootstraps once per process, so
// the flags have to be set before any test touches Dependencies. That is why
// this suite lives in its own package instead of beside the assistant-chat
// tests: those must keep running with tracing off, which is the production
// default.
//
// Chat is turned on here too, and that is not incidental. The trace read
// surface is registered inside the assistant-thread route block, which only
// exists when chat is enabled — so in an environment without a local .env (CI
// is exactly that) the route would be absent and an endpoint test would have to
// skip to stay green. A suite that skips in CI is a suite that is not running
// where it matters, so this one brings up the feature it belongs to instead.
//
// Only the flags are set. Nothing here supplies an LLM provider: the one test
// that needs a real one guards on NAOKI_E2E_REAL_LLM and skips without it.
func TestMain(m *testing.M) {
	_ = os.Setenv("INTERNAL__CHAT__ENABLED", "true")
	_ = os.Setenv("INTERNAL__TRACING__LLM_EXCHANGES", "true")
	_ = os.Setenv("INTERNAL__TRACING__LLM_EXCHANGE_RETENTION_HOURS", "72")
	os.Exit(integration.Run(m))
}
