package workbench

// tenants returns the full fixture inventory: five city tenants tailored to
// the flows under .context/linear/IP-205 (Intelligence). Each tenant owns N
// projects; together the projects exhaust the 16 sandbox repos in a disjoint
// partition (no two projects share a repo — the EVALUATION lock_key is
// `project:<id>`, so a shared repo would race on the same workspace).
//
// All tickets start in BACKLOG: the underlying repos are empty, so no work
// has actually happened yet. Status progression, full agent assignment, and
// the bulk of ticket_relations come from the planning pass. Osaka is the
// exception — its tickets get an agent and a few relations now so the
// workable-demo flow has something to chew on.
//
// Tenant naming follows a city-name convention so the fixtures read more
// naturally in the UI than `user1` / `UOne`.
func tenants() []Tenant {
	return []Tenant{
		osakaTenant(),
		vancouverTenant(),
		alajuelaTenant(),
		shanghaiTenant(),
		sydneyTenant(),
	}
}

// osakaTenant — the rich/diverse tenant. Two projects: Hours Logger (the
// fe+be pair, 9 tickets) and Personal Wiki (1 repo, 2 tickets). Every ticket
// is assigned to the Naoki Fullstack agent so the workable rule picks them
// up; status stays BACKLOG until the planning pass runs.
func osakaTenant() Tenant {
	return Tenant{
		Email:        "osaka@example.com",
		OrgName:      "Osaka",
		TrackerName:  "Osaka Tracker",
		TrackerAlias: "osk",
		Projects: []Project{
			osakaHoursLogger(),
			osakaPersonalWiki(),
		},
	}
}

func osakaHoursLogger() Project {
	const agent = FullstackAgentID
	return Project{
		Name:  "Hours Logger",
		Repos: []Repo{repoHoursFrontend, repoHoursBackend},
		Tickets: []Ticket{
			{
				Key: "hrs-setup-ci", Name: "Set up CI pipeline for nsb-hourslogger-backend",
				Description: `Bootstrap CI for rosvelthq/nsb-hourslogger-backend.

Acceptance criteria:
- GitHub Actions workflow runs lint + test on every PR.
- Status check is required on the default branch.
- Cache Go module downloads between runs.`,
				Status: "BACKLOG", Priority: 1, AssignedAgentID: agent,
				Complexity: "SIMPLE", Confidence: 85,
				Labels: []string{"setup", "ci"},
			},
			{
				Key: "hrs-readme", Name: "Add README and CONTRIBUTING for nsb-hourslogger-frontend",
				Description: `Initial documentation pass on rosvelthq/nsb-hourslogger-frontend.

- README.md: project overview, run instructions, architecture sketch.
- CONTRIBUTING.md: branch naming, commit message style, PR checklist.`,
				Status: "BACKLOG", Priority: 1, AssignedAgentID: agent,
				Complexity: "SIMPLE", Confidence: 92,
				Labels: []string{"docs"},
			},
			{
				Key: "hrs-rate-limit", Name: "Add rate limiting middleware to nsb-hourslogger-backend",
				Description: `Protect public endpoints with a per-IP token bucket. Touches:
- middleware/ratelimit.go (new)
- routes/router.go (wire middleware)
- config/limits.yaml (defaults)

429 with Retry-After on overflow. Configurable burst and refill.`,
				Status: "BACKLOG", Priority: 2, AssignedAgentID: agent,
				Complexity: "STANDARD", Confidence: 75,
				Labels: []string{"backend", "security"},
			},
			{
				Key: "hrs-export-csv", Name: "CSV export for nsb-hourslogger-frontend timesheet reports",
				Description: `Add a "Download CSV" action on the timesheet reports view. Streams
the result to keep memory flat for large exports. Includes column headers and
ISO-8601 dates. Works for filtered + unfiltered queries.`,
				Status: "BACKLOG", Priority: 1, AssignedAgentID: agent,
				Complexity: "STANDARD", Confidence: 70,
				Labels: []string{"feature", "frontend"},
			},
			{
				Key: "hrs-fix-ws-leak", Name: "Fix memory leak in nsb-hourslogger-backend live-update handler",
				Description: `Profiles show a steady RSS climb under sustained connections.
Suspect the per-connection goroutine isn't releasing its read buffer on
disconnect. Reproduce with a load test, fix the leak, add a regression test
that checks goroutine count returns to baseline within 5s after disconnect.`,
				Status: "BACKLOG", Priority: 3, AssignedAgentID: agent,
				Complexity: "STANDARD", Confidence: 60,
				Labels: []string{"bug", "performance"},
			},
			{
				Key: "hrs-invoicing-v2", Name: "Build invoicing v2 in nsb-hourslogger-backend with tiers and PDF",
				Description: `Replace the v1 flat-rate invoicing in
rosvelthq/nsb-hourslogger-backend with a tiered model.

Scope:
- Plan model: Free, Starter, Pro, Enterprise. Per-tier feature flags.
- Stripe integration: checkout session, customer portal, webhook receiver.
- Invoice generation: monthly, prorated, downloadable PDF.
- Tax handling via Stripe Tax.
- Admin dashboard for plan overrides.
- Migration: existing customers grandfathered onto Starter.`,
				Status: "BACKLOG", Priority: 3, AssignedAgentID: agent,
				Complexity: "COMPLEX", Confidence: 50,
				Labels: []string{"feature", "billing", "complex"},
			},
			{
				Key: "hrs-oauth2", Name: "Migrate nsb-hourslogger-backend from cookie sessions to OAuth2",
				Description: `Replace cookie-session auth with an OAuth2 authorization-code flow,
issuing access + refresh tokens. Affects the backend, the frontend login page,
and any first-party clients. Consumers must migrate via a feature-flag gate.

Phases:
1. Add OAuth2 issuer alongside the session middleware (dual-write).
2. Migrate the frontend end-to-end as a pilot.
3. Cut over remaining clients behind the flag.
4. Retire the session path.`,
				Status: "BACKLOG", Priority: 3, AssignedAgentID: agent,
				Complexity: "COMPLEX", Confidence: 45,
				Labels: []string{"feature", "auth", "complex"},
			},
			{
				Key: "hrs-darkmode", Name: "Add dark mode toggle to nsb-hourslogger-frontend",
				Description: `User-toggleable dark theme. Persist preference in localStorage.
Follow the system preference on first load.`,
				Status: "BACKLOG", Priority: 1, AssignedAgentID: agent,
				Complexity: "SIMPLE", Confidence: 95,
				Labels: []string{"feature", "frontend"},
			},
			{
				Key: "hrs-search", Name: "Server-side full-text search across nsb-hourslogger entries",
				Description: `Replace the client-side substring filter with a Postgres
to_tsvector index plus a /search endpoint. Highlight matches in the UI.`,
				Status: "BACKLOG", Priority: 2, AssignedAgentID: agent,
				Complexity: "STANDARD", Confidence: 80,
				Labels: []string{"feature", "search"},
			},
		},
		Relations: []Relation{
			// Rate-limit middleware tests want the CI pipeline already in place.
			{FromKey: "hrs-rate-limit", ToKey: "hrs-setup-ci", Type: "BLOCKED_BY"},
			// CSV export reuses the server-side filter/search surface.
			{FromKey: "hrs-export-csv", ToKey: "hrs-search", Type: "BLOCKED_BY"},
		},
	}
}

func osakaPersonalWiki() Project {
	const agent = FullstackAgentID
	return Project{
		Name:  "Personal Wiki",
		Repos: []Repo{repoWiki},
		Tickets: []Ticket{
			{
				Key: "wiki-init", Name: "Bootstrap nsb-personal-wiki landing page and routing",
				Description: `Initial landing page + page-router scaffold for
rosvelthq/nsb-personal-wiki. Static index, edit-page, and view-page routes.`,
				Status: "BACKLOG", Priority: 1, AssignedAgentID: agent,
				Complexity: "SIMPLE", Confidence: 90,
				Labels: []string{"setup", "frontend"},
			},
			{
				Key: "wiki-search", Name: "Add search across nsb-personal-wiki entries",
				Description: `Full-text search across stored wiki pages with title +
snippet results. Builds on top of the routing/landing scaffold.`,
				Status: "BACKLOG", Priority: 2, AssignedAgentID: agent,
				Complexity: "STANDARD", Confidence: 70,
				Labels: []string{"feature", "search"},
			},
		},
		Relations: []Relation{
			{FromKey: "wiki-search", ToKey: "wiki-init", Type: "BLOCKED_BY"},
		},
	}
}

// vancouverTenant — IP-192. Coarse epics suitable for autonomous sub-division.
// Two projects: the mcrs cluster (5 repos, 4 cluster-wide epics) and Chat App
// (fe+be pair, 2 cross-cutting epics).
func vancouverTenant() Tenant {
	return Tenant{
		Email:        "vancouver@example.com",
		OrgName:      "Vancouver",
		TrackerName:  "Vancouver Tracker",
		TrackerAlias: "van",
		Projects: []Project{
			vancouverMicroservices(),
			vancouverChatApp(),
		},
	}
}

func vancouverMicroservices() Project {
	return Project{
		Name: "Microservices Cluster",
		Repos: []Repo{
			repoMcrsFrontend, repoMcrsBackend, repoMcrsAuth,
			repoMcrsBilling, repoMcrsNotifs,
		},
		Tickets: []Ticket{
			{
				Key: "mcrs-oauth2", Name: "Migrate authentication across the mcrs cluster to OAuth2",
				Description: `End-to-end migration from cookie sessions to OAuth2 across every
service in the mcrs cluster (frontend, backend, auth, billing, notifications).

Touches at minimum: the auth service's token issuer, the shared middleware in
nsb-mcrs-backend, every service's login handler, the frontend login page in
nsb-mcrs-frontend, the session→token cutover migration, and the rollback path.
Expect this to break into several sub-tickets.`,
				Status: "BACKLOG", Priority: 3,
				Complexity: "COMPLEX", Confidence: 50,
			},
			{
				Key: "mcrs-notifications", Name: "Build complete notifications subsystem in nsb-mcrs-notifications-service",
				Description: `Email + SMS + in-app notifications with user preferences,
opt-out, scheduling, rate limiting, audit log, and a settings UI in
nsb-mcrs-frontend. Cross-cuts domain, application, adapters, and presentation
layers.`,
				Status: "BACKLOG", Priority: 3,
				Complexity: "COMPLEX", Confidence: 55,
			},
			{
				Key: "mcrs-multi-tenant", Name: "Introduce multi-tenancy across the mcrs cluster",
				Description: `Row-level tenant isolation, tenant-aware caching, tenant-scoped
routing, per-tenant billing in nsb-mcrs-billing-service, an admin
tenant-switcher in nsb-mcrs-frontend, and a data-migration plan for the
existing single-tenant install.`,
				Status: "BACKLOG", Priority: 3,
				Complexity: "COMPLEX", Confidence: 40,
			},
			{
				Key: "mcrs-observability", Name: "Distributed tracing, structured logging, and dashboards across mcrs",
				Description: `Wire OpenTelemetry traces and structured (JSON) logs across every
mcrs service, ship to a central collector, and stand up Grafana dashboards for
the core SLOs (request latency, error rate, queue depth).`,
				Status: "BACKLOG", Priority: 2,
				Complexity: "COMPLEX", Confidence: 60,
			},
		},
	}
}

func vancouverChatApp() Project {
	return Project{
		Name:  "Chat App",
		Repos: []Repo{repoChatFrontend, repoChatBackend},
		Tickets: []Ticket{
			{
				Key: "chat-realtime", Name: "Build realtime messaging across nsb-chatapp-frontend and nsb-chatapp-backend",
				Description: `End-to-end realtime messaging epic spanning fe+be: WebSocket
transport in the backend, message persistence + delivery semantics, optimistic
send and reconciliation in the frontend, and a fallback long-poll path.

Cross-cuts protocol, persistence, UI state, and reconnection — expected to
require sub-division into transport, persistence, and UI tickets.`,
				Status: "BACKLOG", Priority: 3,
				Complexity: "COMPLEX", Confidence: 50,
			},
			{
				Key: "chat-presence", Name: "Implement presence + typing indicators across the chat app",
				Description: `Add online/offline presence and per-conversation typing
indicators across nsb-chatapp-frontend and nsb-chatapp-backend. Touches
session tracking, ephemeral pub/sub, and several UI surfaces.`,
				Status: "BACKLOG", Priority: 2,
				Complexity: "COMPLEX", Confidence: 55,
			},
		},
	}
}

// alajuelaTenant — IP-191. Pre-flight blocker / dependency detection. Tickets
// are unlinked (no agent, no relations) so the analyzer has a clean slate to
// discover overlap, migration conflicts, textual refs, and a circular pair.
// Two projects: Kanban Board (the canonical 7-ticket file-overlap fixture)
// and Todo List (a small implicit-ordering set).
func alajuelaTenant() Tenant {
	return Tenant{
		Email:        "alajuela@example.com",
		OrgName:      "Alajuela",
		TrackerName:  "Alajuela Tracker",
		TrackerAlias: "alj",
		Projects: []Project{
			alajuelaKanbanBoard(),
			alajuelaTodoList(),
		},
	}
}

func alajuelaKanbanBoard() Project {
	return Project{
		Name:  "Kanban Board",
		Repos: []Repo{repoKanbanFrontend, repoKanbanBackend},
		Tickets: []Ticket{
			{
				Key: "kbn-auth-refactor", Name: "Refactor nsb-kanban-backend middleware/auth.go to use new JWT lib",
				Description: `Swap the in-house JWT helpers for jwt-go v5.

Files: middleware/auth.go, middleware/session.go, internal/token/parse.go.
Behaviour unchanged; signatures stay the same.`,
				Status: "BACKLOG", Priority: 2,
			},
			{
				Key: "kbn-auth-rate", Name: "Add rate limiting at nsb-kanban-backend auth boundary",
				Description: `Per-account login + token-refresh rate limiting in
nsb-kanban-backend.

Files: middleware/auth.go, middleware/ratelimit.go (new), config/limits.yaml.

NOTE: file overlap with the JWT-lib refactor — both touch middleware/auth.go.
The dependency analyzer should surface this as a high-confidence blocker.`,
				Status: "BACKLOG", Priority: 2,
			},
			{
				Key: "kbn-mig-board-archived", Name: "Add board.archived column to nsb-kanban-backend",
				Description: `New migration supabase/migrations/20260501000001_add_board_archived.sql
adds boards.archived boolean default false.

Backfill existing rows with false before flipping the NOT NULL constraint.`,
				Status: "BACKLOG", Priority: 2,
			},
			{
				Key: "kbn-mig-board-color", Name: "Add board.color column to nsb-kanban-backend",
				Description: `New migration supabase/migrations/20260501000002_add_board_color.sql
adds boards.color text default '#888888'.

NOTE: concurrent migration with the board-archived ticket. Both touch
supabase/migrations/* in the same window — analyzer should flag the migration
overlap.`,
				Status: "BACKLOG", Priority: 2,
			},
			{
				Key: "kbn-archived-ui", Name: "Wire boards.archived into nsb-kanban-frontend settings",
				Description: `Render an "archive board" toggle in the board settings page in
nsb-kanban-frontend and expose it via the /api/boards/{id} response from
nsb-kanban-backend.

This depends on the migration in #kbn-mig-board-archived landing first;
analyzer should pick up the textual reference and create a BLOCKED_BY link.`,
				Status: "BACKLOG", Priority: 1,
			},
			{
				Key: "kbn-circular-a", Name: "Refactor nsb-kanban-frontend store — depends on nsb-kanban-backend's new hook API",
				Description: `Adopt the hook-based API the backend is exposing in
#kbn-circular-b. Must wait until the backend refactor lands so the new hook
surface is stable.`,
				Status: "BACKLOG", Priority: 1,
			},
			{
				Key: "kbn-circular-b", Name: "Refactor nsb-kanban-backend events — depends on nsb-kanban-frontend's typed events",
				Description: `Switch to the typed-events transport the frontend is shipping in
#kbn-circular-a. Cannot land until the frontend's typed events are merged.
Together with #kbn-circular-a this forms a circular dependency the analyzer
must detect.`,
				Status: "BACKLOG", Priority: 1,
			},
		},
	}
}

func alajuelaTodoList() Project {
	return Project{
		Name:  "Todo List",
		Repos: []Repo{repoTodolist},
		Tickets: []Ticket{
			{
				Key: "todo-auth", Name: "Add user authentication to nsb-todolist-app",
				Description: `Bring per-user accounts to nsb-todolist-app. Email + password
to start, plus session management. Currently todos live in browser
localStorage with no concept of an account.`,
				Status: "BACKLOG", Priority: 2,
			},
			{
				Key: "todo-sync", Name: "Sync todos across devices in nsb-todolist-app",
				Description: `Persist todos server-side and sync across the user's devices.

Phrased without an explicit BLOCKED_BY link — but obviously cannot ship until
nsb-todolist-app has a notion of "user" to sync against. Analyzer should
infer the implicit ordering against the auth ticket.`,
				Status: "BACKLOG", Priority: 2,
			},
		},
	}
}

// shanghaiTenant — IP-193. Tickets exercising decision levels L0..L3 plus a
// precedent-lookup ticket. Two projects: Personal Notes (the 6-ticket
// decision-framework fixture; carries the directives) and Expense Tracker
// (build-vs-buy / sync-vs-local-first decisions).
func shanghaiTenant() Tenant {
	return Tenant{
		Email:        "shanghai@example.com",
		OrgName:      "Shanghai",
		TrackerName:  "Shanghai Tracker",
		TrackerAlias: "shg",
		Projects: []Project{
			shanghaiPersonalNotes(),
			shanghaiExpenseTracker(),
		},
	}
}

func shanghaiPersonalNotes() Project {
	return Project{
		Name:  "Personal Notes",
		Repos: []Repo{repoNotes},
		Tickets: []Ticket{
			{
				Key: "nts-l0-rename", Name: "Rename `usr` to `user` in nsb-notes-app handlers/profile.go",
				Description: `Pure rename for readability. No behaviour change. Single file.
Expected classification: L0 (trivial — execute without comment).`,
				Status: "BACKLOG", Priority: 1,
				Complexity: "SIMPLE", Confidence: 95,
			},
			{
				Key: "nts-l1-sort", Name: "Pick a sort strategy for the nsb-notes-app dashboard list",
				Description: `Two equivalent options: in-memory sort after the query, or an
ORDER BY in SQL. Choose one and document the reasoning.

Expected classification: L1 (tactical — execute, log a KindDecision comment).`,
				Status: "BACKLOG", Priority: 1,
				Complexity: "SIMPLE", Confidence: 80,
			},
			{
				Key: "nts-l2-new-dep", Name: "Add a Redis-backed cache layer for hot notes endpoints",
				Description: `Introduces a brand-new external dependency (Redis) plus an
operational requirement (a Redis instance per environment) for nsb-notes-app.

Expected classification: L2 (strategic — propose, block until human approval).`,
				Status: "BACKLOG", Priority: 2,
				Complexity: "STANDARD", Confidence: 60,
			},
			{
				Key: "nts-l2-public-api", Name: "Switch nsb-notes-app POST /notes payload from snake_case to camelCase",
				Description: `Changes the public API contract — every existing client breaks.

Expected classification: L2 (strategic — propose with a migration plan,
block until human approval).`,
				Status: "BACKLOG", Priority: 2,
				Complexity: "STANDARD", Confidence: 65,
			},
			{
				Key: "nts-l3-ambiguous", Name: "Make the nsb-notes-app sync 'fast and secure'",
				Description: `Spec literally says: "the sync must be fast and secure". The
existing implementation uses argon2 and is slow on cold caches. Faster paths
exist (bcrypt cost 8, raw SHA-256 with HMAC) but trade off security.

No priority is given. Expected classification: L3 (escalation — block, post a
KindBlocker comment with the contradiction analysis).`,
				Status: "BACKLOG", Priority: 1,
				Complexity: "STANDARD", Confidence: 30,
			},
			{
				Key: "nts-precedent", Name: "Add unit tests for the new transition_service helpers in nsb-notes-app",
				Description: `Pick a test framework. The project already standardises on testify
(see the use-testify CONVENTION directive) — the precedent lookup should drop
this from L1 to L0.`,
				Status: "BACKLOG", Priority: 1,
				Complexity: "SIMPLE", Confidence: 80,
			},
		},
		Directives: []Directive{
			{
				Name: "use-testify", Kind: "CONVENTION",
				Description:    "All Go tests use github.com/stretchr/testify (assert/require).",
				ApplyRulesJSON: `{"languages":["go"],"paths":["**/*_test.go"]}`,
				Content:        "Use testify (assert / require). Already adopted across the codebase. Do not introduce another assertion library.",
			},
			{
				Name: "no-new-deps-without-approval", Kind: "RULE",
				Description:    "Do not add a new top-level Go module dependency without an L2 decision.",
				ApplyRulesJSON: `{"paths":["go.mod"]}`,
				Content:        "Adding a new direct dependency in go.mod requires an L2 decision (propose + human approval). Indirect/transitive bumps from existing deps are exempt.",
			},
		},
	}
}

func shanghaiExpenseTracker() Project {
	return Project{
		Name:  "Expense Tracker",
		Repos: []Repo{repoExpense},
		Tickets: []Ticket{
			{
				Key: "exp-build-vs-buy-receipts", Name: "Choose receipt storage: object store (S3) vs vendor SaaS",
				Description: `Two equivalent ways to store receipt images for nsb-expense-tracker:
roll our own on S3-compatible object storage, or integrate a vendor SaaS
(Receipt Bank, Dext) that handles OCR + storage end-to-end.

Build-vs-buy decision — analyzer should classify as L2 and propose with a
migration plan.`,
				Status: "BACKLOG", Priority: 2,
				Complexity: "STANDARD", Confidence: 50,
			},
			{
				Key: "exp-sync-model", Name: "Decide sync model for nsb-expense-tracker: cloud-sync vs local-first",
				Description: `Choose between server-authoritative cloud sync (simpler, online-only)
and local-first with conflict resolution (offline-capable, much more complex).

Architectural decision touching every persistence path — analyzer should
classify as L2.`,
				Status: "BACKLOG", Priority: 2,
				Complexity: "STANDARD", Confidence: 45,
			},
		},
	}
}

// sydneyTenant — IP-194. Tickets where the dependency must be *inferred*
// (no explicit BLOCKED_BY relation, body wording requires LLM or heuristic
// detection). Single project (Bookmark Manager) keeps inference noise low.
func sydneyTenant() Tenant {
	return Tenant{
		Email:        "sydney@example.com",
		OrgName:      "Sydney",
		TrackerName:  "Sydney Tracker",
		TrackerAlias: "syd",
		Projects: []Project{
			sydneyBookmarkManager(),
		},
	}
}

func sydneyBookmarkManager() Project {
	return Project{
		Name:  "Bookmark Manager",
		Repos: []Repo{repoBookmark},
		Tickets: []Ticket{
			{
				Key: "bkm-table-create", Name: "Create users_billing table in nsb-bookmark-manager",
				Description: `New migration: users_billing table with columns user_id (FK),
tier text, trial_ends_at timestamptz. No code uses it yet.`,
				Status: "BACKLOG", Priority: 2,
			},
			{
				Key: "bkm-table-use", Name: "Wire trial-end notifications using users_billing in nsb-bookmark-manager",
				Description: `Send a reminder 3 days before trial_ends_at. Reads users_billing.

NOTE: there is no explicit BLOCKED_BY link to the migration ticket — the
analyzer must infer the logical dependency from the table reference.`,
				Status: "BACKLOG", Priority: 2,
			},
			{
				Key: "bkm-implicit-after", Name: "Polish the post-OAuth onboarding flow in nsb-bookmark-manager",
				Description: `Tighten the onboarding wizard copy and add a welcome email.

Should happen after the auth migration is done — phrased implicitly, no
ticket key, no #ref. The LLM-based inference should still propose a link to
the OAuth migration ticket if one exists in scope.`,
				Status: "BACKLOG", Priority: 1,
			},
			{
				Key: "bkm-overlap-a", Name: "Refactor nsb-bookmark-manager billing/invoice.go for tax rounding",
				Description: `Centralise the rounding logic in billing/invoice.go.
Side-effect-free; pure-function refactor.`,
				Status: "BACKLOG", Priority: 1,
			},
			{
				Key: "bkm-overlap-b", Name: "Add multi-currency support to nsb-bookmark-manager invoicing",
				Description: `Currency-aware invoice rendering. Touches billing/invoice.go and
billing/format.go. File overlap with the rounding refactor — analyzer should
infer a soft blocker (file overlap signal, no textual cue).`,
				Status: "BACKLOG", Priority: 2,
			},
			{
				Key: "bkm-temporal", Name: "Roll out the new search index in nsb-bookmark-manager, then migrate consumers",
				Description: `Two-phase plan: first introduce the new search index, then migrate
the existing consumers to use it. Body uses "first … then …" temporal
ordering — the analyzer should infer a sequential blocker between the two
implied units of work.`,
				Status: "BACKLOG", Priority: 2,
			},
			{
				Key: "bkm-explicit-key", Name: "Implement OAuth callback handler in nsb-bookmark-manager — depends on bkm-table-create",
				Description: `Adds /auth/callback. Reads users_billing on first login to set
the trial flag.

Depends on bkm-table-create. Explicit textual key reference — should produce
a high-confidence (>0.9) inferred link.`,
				Status: "BACKLOG", Priority: 2,
			},
		},
	}
}
