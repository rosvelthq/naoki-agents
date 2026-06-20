// Package blockerlab stages workbench Alajuela fixtures for automatic QA of
// dependencyanalyzer WireOnStart / Phase 2 blocker detection (IP-191 textual
// reference). Prerequisite: workbench seed (applied automatically when Alajuela
// tickets are missing). Re-running is idempotent.
package blockerlab

import (
	"context"
	"fmt"

	"naokiagents/scripts/service-seed/internal/registry"
	"naokiagents/scripts/service-seed/internal/wiring"
)

type set struct{}

func (set) Name() string { return "blocker-lab" }

func (s set) Seed(ctx context.Context, deps *wiring.Deps) error {
	if err := ensurePrerequisites(ctx, deps); err != nil {
		return err
	}
	if err := applyTextualReference(ctx, deps); err != nil {
		return fmt.Errorf("textual reference scenario: %w", err)
	}
	return nil
}

func ensurePrerequisites(ctx context.Context, deps *wiring.Deps) error {
	_, err := lookupTicketInProject(ctx, deps, projectKanbanBoard, ticketAuthDesignName)
	if err == nil {
		return nil
	}
	if !isNotFound(err) {
		return err
	}
	wb, ok := registry.Get("workbench")
	if !ok {
		return fmt.Errorf("workbench seed set not registered; run: go run -C scripts/service/seed . workbench")
	}
	if err := wb.Seed(ctx, deps); err != nil {
		return fmt.Errorf("workbench (prerequisite): %w", err)
	}
	return nil
}

func init() {
	registry.Register(set{})
}
