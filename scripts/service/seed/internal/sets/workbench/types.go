package workbench

// OrgFixture is one user + the org it owns plus N projects under that org. Each
// project owns its own tracker, repos, tickets, relations, and directives.
// The seeder loops projects so two projects in the same org can pull from a
// disjoint slice of the sandbox repo inventory.
type OrgFixture struct {
	Email   string
	OrgName string

	// TrackerName / TrackerAlias act as the *prefix* used to derive a
	// per-project tracker — `<TrackerName> — <ProjectName>` and
	// `<TrackerAlias>-<projectSlug>`. Trackers are project-scoped at
	// the schema level (UNIQUE on (project_id, alias)).
	TrackerName  string
	TrackerAlias string

	Projects []Project
}

// Project is a project + the repo bundle, ticket fixtures, relations, and
// directives attached to it. The project's tracker is derived from the
// org fixture's tracker prefix (see OrgFixture.TrackerName).
type Project struct {
	Name string

	Repos      []Repo
	Tickets    []Ticket
	Relations  []Relation
	Directives []Directive
}

// Repo is a vcs_repository_links fixture row. The project is bound to a real
// (sandbox) repo under the rosvelthq GitHub installation. The installation
// row is seeded by ensureGitHubInstallation; repos look it up by
// (provider, installation_rid). The repository_rid + full_name pairs are
// pinned because the underlying rosvelthq/nsb-* repos are sandboxes and their
// GitHub ids are stable.
type Repo struct {
	RepositoryRID int64
	FullName      string
	DefaultBranch string // empty defaults to "main"
}

// Ticket is a fixture row inserted into the `tickets` table. Key is fixture-
// local — used only to reference this ticket from a Relation declaration.
// AssignedAgentID empty means user-owned ("unlinked" — the dependency
// analyzer can examine it; the workable rule won't pick it up).
type Ticket struct {
	Key             string
	Name            string
	Description     string
	Status          string // BACKLOG | TODO | DOING | REVIEWING | BLOCKED | DONE | CANCELLED
	Substatus       string
	Priority        int
	AssignedAgentID string // "" or FullstackAgentID
	Effort          string // "" | LIGHT | MODERATE | HEAVY
	Confidence      int    // 0 (unset) or 1..100
	Labels          []string
}

// Relation is a fixture-local edge between two tickets identified by their
// fixture Key. Type matches ticket.RelationType ("CHILD_OF" or "BLOCKED_BY").
type Relation struct {
	FromKey string
	ToKey   string
	Type    string
}

// ExtraMember is a collaborator account joined to existing workbench orgs
// (and their projects) after the owner OrgFixture rows are applied.
type ExtraMember struct {
	Email    string
	OrgRoles []ExtraOrgRole
}

// ExtraOrgRole is org membership plus project roles under that org.
type ExtraOrgRole struct {
	OrgName  string
	Projects []ExtraProjectRole
}

// ExtraProjectRole assigns a prj_roles.name (admin | member | viewer) on a
// project. Project names are globally unique in the workbench fixtures.
type ExtraProjectRole struct {
	ProjectName string
	Role        string
}

// Directive is a project directive (used by IP-193 to test precedent
// lookup). ApplyRulesJSON is raw JSON — empty defaults to "{}".
type Directive struct {
	Name           string
	Kind           string // COMMAND | CONVENTION | RULE | WORKFLOW | GUIDE
	Description    string
	ApplyRulesJSON string
	Content        string
}
