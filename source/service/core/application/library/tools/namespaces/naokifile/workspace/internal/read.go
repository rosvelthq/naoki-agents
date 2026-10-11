package internal

import (
	"context"
	"fmt"

	"naokiagents/service/core/application/library/tools/internal/core"
	"naokiagents/service/core/ports/output"
)

const RelativePath = ".naoki/NAOKIFILE"

// ReadNaokifileBytes loads workspace NAOKIFILE content without touching Lab drafts.
func ReadNaokifileBytes(ctx context.Context, env output.Environment) ([]byte, error) {
	abs, err := core.ResolveWorkspacePath(RelativePath)
	if err != nil {
		return nil, err
	}
	data, err := core.EnvReadFile(ctx, env, abs)
	if err != nil {
		return nil, fmt.Errorf("%s is missing or unreadable: %w", RelativePath, err)
	}
	if len(data) == 0 {
		return nil, fmt.Errorf("%s is empty", RelativePath)
	}
	return data, nil
}
