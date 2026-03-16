package git

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"strings"

	"naokiagents/core/ports"
)

// Compile-time interface check.
var _ ports.CommandRunner = OSCommandRunner{}

// OSCommandRunner executes commands via os/exec.
type OSCommandRunner struct{}

func (OSCommandRunner) Run(ctx context.Context, dir string, name string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		combined := strings.TrimSpace(stderr.String() + "\n" + stdout.String())
		return "", fmt.Errorf("%s %s: %w: %s", name, strings.Join(args, " "), err, combined)
	}
	return strings.TrimSpace(stdout.String()), nil
}
