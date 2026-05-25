// Package workbench seeds five distinct tenants used to drive end-to-end
// flows from the workbench against the upcoming intelligence features
// (IP-191 blocker detection, IP-192 sub-division, IP-193 decision framework,
// IP-194 proactive inference).
//
// Tenants are named after world cities: Osaka (the rich/diverse fixture
// — every ticket assigned to the Naoki Fullstack agent so the workable rule
// picks them up, statuses span BACKLOG → DONE), and Vancouver / Alajuela / Shanghai /
// Sydney for the four analyzer flows above. Analyzer tenants' tickets are
// deliberately *unlinked* (no agent assignment, no ticket_relations rows) so
// the analyzer use cases have something concrete to detect, classify, or
// infer against. Each project owns a coherent repo bundle (fe+be pair, mcrs
// cluster, or single app) drawn from the rosvelthq sandbox inventory.
//
// VCS infrastructure — the rosvelthq GitHub installation row — is seeded
// here too. The provider-native ids (installation_rid, account_rid) are
// pinned as constants below; the rosvelthq install is stable and the values
// don't churn. This keeps the seeder self-sufficient: a fresh `supabase db
// reset` followed by `seed workbench` lands a working DB without needing the
// out-of-band workbench install flow first.
//
// Idempotent: re-running against the same DB is a no-op. Each row is guarded
// by a SELECT on its natural key (or ON CONFLICT DO NOTHING).
package workbench

import (
	"context"
	"fmt"

	"naokiagents/scripts/service-seed/internal/registry"
	"naokiagents/scripts/service-seed/internal/wiring"
)

// FullstackAgentID matches source/service/core/domain/agent.FullstackAgentID.
// Duplicated as a string literal so the seeder module stays free of
// service-package transitive deps (same rationale as the demo set).
const (
	FullstackAgentID   = "00000000-0000-4000-8000-00000000a401"
	FullstackAgentName = "Naoki Fullstack"

	// Pinned identifiers for the rosvelthq sandbox GitHub installation.
	// installation_rid is the numeric installation id GitHub assigns when
	// the App is installed on the org; account_rid is the org's GitHub user
	// id. Both are stable for the lifetime of the install — pinning them
	// here lets the seeder recreate the `vcs_installations` row from scratch
	// after a `supabase db reset` without going through the OAuth flow.
	rosvelthqInstallationRID = "132941776"
	rosvelthqAccountRID      = int64(285268766)
	rosvelthqAccountLogin    = "naoki-private-repos"

	// Pinned GitHub OAuth identity cloned onto every city tenant so the
	// `vcs_user_identities` table is shaped correctly after a fresh
	// `db reset`. The token is intentionally a placeholder — clones,
	// pushes, PR ops, and analyzer flows all auth via the App installation
	// (fresh token minted from the App's private key at call time), so the
	// user-OAuth token is never actually exercised by workbench flows. Only
	// flows that explicitly act *as the user* would 401, and we have none.
	workbenchUserAccountRID = int64(97069334)
	workbenchUserLogin      = "MY-RV"
	workbenchUserToken      = "ghu_workbench_placeholder_not_a_real_token"
	workbenchUserScopes     = ""
)

type set struct{}

func (set) Name() string { return "workbench" }

func (s set) Seed(ctx context.Context, deps *wiring.Deps) error {
	if err := ensureFullstackAgent(ctx, deps); err != nil {
		return fmt.Errorf("agent: %w", err)
	}
	if err := ensureGitHubInstallation(ctx, deps); err != nil {
		return fmt.Errorf("github installation: %w", err)
	}
	if err := ensureTemplates(ctx, deps); err != nil {
		return fmt.Errorf("templates: %w", err)
	}
	for _, t := range tenants() {
		if err := applyTenant(ctx, deps, t); err != nil {
			return fmt.Errorf("tenant %s: %w", t.Email, err)
		}
	}
	for _, m := range extraMembers() {
		if err := applyExtraMember(ctx, deps, m); err != nil {
			return fmt.Errorf("member %s: %w", m.Email, err)
		}
	}
	return nil
}

func init() {
	registry.Register(set{})
}
