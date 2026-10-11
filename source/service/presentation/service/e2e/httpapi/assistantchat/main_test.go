//go:build integration

package assistantchat

import (
	"os"
	"testing"

	"naokiagents/service/presentation/service/e2e/internal/integration"
)

func TestMain(m *testing.M) {
	os.Exit(integration.Run(m))
}
