// Command build regenerates dist/agent.min.js from web/src. Run it from the
// module root, through the directive in script.go:
//
//	go generate ./...        (in source/services/previewagent)
//
// TestBundleIsFresh fails while the committed file differs from this output.
package main

import (
	"fmt"
	"os"
	"path/filepath"

	"naokiagents/services/previewagent/internal/bundle"
)

func main() {
	out, err := bundle.Build(".")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	dst := filepath.FromSlash(bundle.Output)
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if err := os.WriteFile(dst, out, 0o644); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Printf("wrote %s (%d bytes)\n", bundle.Output, len(out))
}
