package previewagent

import (
	"bytes"
	"testing"

	agentbundle "naokiagents/services/previewagent/internal/bundle"
)

// TestBundleIsFresh rebuilds web/src in memory with the pinned esbuild and
// fails if the committed (and embedded) dist/agent.min.js differs, so a
// TypeScript change cannot ship without its bundle and CI needs no Node.
func TestBundleIsFresh(t *testing.T) {
	built, err := agentbundle.Build(".")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(built, bundle) {
		t.Fatalf("%s is stale (%d bytes committed, %d built): run `go generate ./...` in source/services/previewagent and commit the result",
			agentbundle.Output, len(bundle), len(built))
	}
}
