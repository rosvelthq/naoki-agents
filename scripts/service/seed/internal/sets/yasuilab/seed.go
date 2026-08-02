// Package yasuilab seeds the Yasui SaaS demo org: one organization, one
// project, and the five yasui-* service repositories linked for Open /
// Environments demos.
package yasuilab

import (
	"context"
	"fmt"

	"naokiagents/scripts/service-seed/internal/registry"
	"naokiagents/scripts/service-seed/internal/sets/workbench"
	"naokiagents/scripts/service-seed/internal/wiring"
)

const (
	orgName      = "Yasui"
	projectName  = "Yasui Platform"
	trackerName  = "Yasui Tracker"
	trackerAlias = "yasui"
	ownerEmail   = "yasui@example.com"
)

// Pinned GitHub ids for naoki-private-repos/yasui-* (stable for this org).
// Link order matters for Environments: last linked repo is the browser entry
// (customer-workspace).
var (
	repoEdgeGateway = workbench.Repo{
		RepositoryRID: 1311456762,
		FullName:      "naoki-private-repos/yasui-edge-gateway",
		DefaultBranch: "main",
	}
	repoIdentity = workbench.Repo{
		RepositoryRID: 1311456735,
		FullName:      "naoki-private-repos/yasui-identity-access",
		DefaultBranch: "main",
	}
	repoPlatform = workbench.Repo{
		RepositoryRID: 1311456704,
		FullName:      "naoki-private-repos/yasui-platform-operations",
		DefaultBranch: "main",
	}
	repoOpsConsole = workbench.Repo{
		RepositoryRID: 1311456789,
		FullName:      "naoki-private-repos/yasui-operations-console",
		DefaultBranch: "main",
	}
	repoCustomerWorkspace = workbench.Repo{
		RepositoryRID: 1311456808,
		FullName:      "naoki-private-repos/yasui-customer-workspace",
		DefaultBranch: "main",
	}
)

type set struct{}

func (set) Name() string { return "yasuilab" }

func (s set) Seed(ctx context.Context, deps *wiring.Deps) error {
	if err := workbench.EnsureGitHubInstallation(ctx, deps); err != nil {
		return fmt.Errorf("github installation: %w", err)
	}
	if err := workbench.ApplyOrgFixture(ctx, deps, yasuiFixture()); err != nil {
		return fmt.Errorf("yasui org fixture: %w", err)
	}
	return nil
}

func yasuiFixture() workbench.OrgFixture {
	return workbench.OrgFixture{
		Email:        ownerEmail,
		OrgName:      orgName,
		TrackerName:  trackerName,
		TrackerAlias: trackerAlias,
		Projects: []workbench.Project{{
			Name: projectName,
			Repos: []workbench.Repo{
				repoEdgeGateway,
				repoIdentity,
				repoPlatform,
				repoOpsConsole,
				repoCustomerWorkspace,
			},
			Tickets: []workbench.Ticket{{
				Key:             "yasui-demo-env",
				Name:            "Open Yasui demo environment",
				Description:     "Open an environment from the five yasui-* services (gateway, identity, platform, ops console, customer workspace). Login: owner@yasui.local / Owner1! (Keycloak) after services are up.",
				Status:          "TO_DO",
				Priority:        1,
				AssignedAgentID: workbench.FullstackAgentID,
				Effort:          "MODERATE",
				Confidence:      90,
				Labels:          []string{"yasui", "demo", "environment"},
			}},
		}},
	}
}

func init() {
	registry.Register(set{})
}
