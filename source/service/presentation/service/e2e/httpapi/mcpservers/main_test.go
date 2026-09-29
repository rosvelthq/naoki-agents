//go:build integration

package mcpservers

import (
	"os"
	"testing"

	"naokiagents/service/presentation/service/e2e/internal/integration"
)

func TestMain(m *testing.M) {
	os.Exit(integration.Run(m))
}
