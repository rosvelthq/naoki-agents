package workbench

// Tenant is one user + the org it owns plus N projects under that org. Each
// project owns its own tracker, repos, tickets, relations, and directives.
// The seeder loops projects so two projects in the same org can pull from a
// disjoint slice of the sandbox repo inventory.
type Tenant struct {
	Email   string
	OrgName string

	// One internal ticket tracker per tenant (organization-scoped — the
	// schema's natural key is (organization_id, alias), and tickets carry
	// only ticket_tracker_id, not project_id). All projects under this
	// tenant share this single tracker; ticket→project association is
	// fuzzy / inferred rather than a hard FK.
	TrackerName  string
	TrackerAlias string

	Projects []Project
}

// Project is a project + the repo bundle, ticket fixtures, relations, and
// directives attached to it. There is no per-project tracker — tickets sit
// on the tenant-level tracker (see Tenant.TrackerName).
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
	Complexity      string // "" | SIMPLE | STANDARD | COMPLEX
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

// Directive is a project directive (used by IP-193 to test precedent
// lookup). ApplyRulesJSON is raw JSON — empty defaults to "{}".
type Directive struct {
	Name           string
	Kind           string // COMMAND | CONVENTION | RULE | WORKFLOW | GUIDE
	Description    string
	ApplyRulesJSON string
	Content        string
}
