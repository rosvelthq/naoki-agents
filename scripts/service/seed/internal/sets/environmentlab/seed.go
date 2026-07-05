// Package environmentlab seeds a minimal fullstack-style project ready for environment
// smoke tests: backend + worker + frontend repos with virtual NAOKIFILE + succeeded
// image builds. Last linked repo is the browser entry (frontend).
package environmentlab

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"naokiagents/scripts/service-seed/internal/registry"
	"naokiagents/scripts/service-seed/internal/wiring"
)

type set struct{}

func (set) Name() string { return "environmentlab" }

func (s set) Seed(ctx context.Context, deps *wiring.Deps) error {
	if err := ensurePrerequisites(ctx, deps); err != nil {
		return err
	}
	if err := applyEnvironmentLab(ctx, deps); err != nil {
		return fmt.Errorf("environment lab: %w", err)
	}
	return nil
}

func ensurePrerequisites(ctx context.Context, deps *wiring.Deps) error {
	_, err := lookupOrgID(ctx, deps, orgName)
	if err == nil {
		return nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	wb, ok := registry.Get("workbench")
	if !ok {
		return fmt.Errorf("workbench seed set not registered")
	}
	if err := wb.Seed(ctx, deps); err != nil {
		return fmt.Errorf("workbench (prerequisite): %w", err)
	}
	return nil
}

func lookupOrgID(ctx context.Context, deps *wiring.Deps, name string) (string, error) {
	var id string
	err := deps.DB.QueryRowContext(ctx,
		`SELECT id FROM org_organizations WHERE name = $1 LIMIT 1`, name,
	).Scan(&id)
	return id, err
}

func init() {
	registry.Register(set{})
}
