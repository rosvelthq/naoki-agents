// Package installation handles GitHub `installation` webhook events.
//
// Installations are global (no organization scoping) and are an executional concern:
// the row is what the agent uses to mint installation tokens. We track the
// lifecycle (active / suspended / deleted) so the registry can stop using a
// suspended/deleted installation, and so audit info recorded by the install
// callback (plan 02) survives round-trips.
//
// We deliberately do NOT persist the repository list: discovery of "what
// repos can this user link" goes through per-user OAuth (plan 07) at request
// time, and execution (clone, PR ops) calls the GitHub API on demand.
//
// Audit note: the webhook cannot supply installed_by_user_id — only the
// install callback (plan 02) knows that. The underlying Upsert preserves any
// previously-recorded value via COALESCE.
//
// TODO(plan-07): once repo→project links exist, installation.deleted must
// cascade-disable those links. Flagged here because the link table is out of
// scope for plan-03.
package installation

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	installations output.VCSInstallationRepository
}

func NewUseCase(installations output.VCSInstallationRepository) *UseCase {
	return &UseCase{installations: installations}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
