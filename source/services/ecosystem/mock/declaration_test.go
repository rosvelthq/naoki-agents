package mock

import (
	"testing"

	ecosystemcontract "naokiagents/services/ecosystem"
	"naokiagents/services/ecosystem/internal/bridge"
)

// TestShippedDeclarationIsUsable: the declaration is data, and data goes
// stale. A declaration that the bridge refuses, or that names a capability
// twice, or that has no driver name, must fail beside the driver that ships it.
func TestShippedDeclarationIsUsable(t *testing.T) {
	if _, err := bridge.New(&Provider{}, declaration); err != nil {
		t.Fatalf("New() error = %v", err)
	}
	seen := make(map[ecosystemcontract.Capability]bool, len(declaration.Capabilities))
	for _, capability := range declaration.Capabilities {
		if capability == "" {
			t.Error("declares an empty capability")
		}
		if seen[capability] {
			t.Errorf("declares %q twice", capability)
		}
		seen[capability] = true
	}
}
