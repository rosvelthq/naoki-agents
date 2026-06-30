package workbench

// orgFixtures returns the full fixture inventory: six city org fixtures tailored to
// the flows under .context/linear/IP-205 (Intelligence). Each org fixture owns N
// projects; together the projects exhaust the 16 sandbox repos in a disjoint
// partition (no two projects share a repo — the EVALUATION lock_key is
// `project:<id>`, so a shared repo would race on the same workspace).
//
// Ticket text is grounded in the actual state of .context/repositories: 5 of
// the 16 sandbox repos carry real code (bookmark-manager: PHP/Laravel 13;
// chatapp-backend: Kotlin/Spring Boot 4; mcrs-auth-service: C#/.NET 4.7.2/Owin;
// mcrs-billing-service: Python/Django; mcrs-notifications-service: Java/Spring
// via Gradle), the other 11 are README-only stubs. None ship a NAOKIFILE yet.
//
// Status distribution is logical, not uniform: tickets that are immediately
// pickable by EVALUATION sit in TODO (29); tickets that are explicitly
// BLOCKED_BY another, target an implicit dependency, or represent further-out
// epics stay in BACKLOG (13) so the analyzer/inference flows still see them
// but EVALUATION does not pull them prematurely.
//
// OrgFixture naming follows a city-name convention so the fixtures read more
// naturally in the UI than `user1` / `UOne`.
func orgFixtures() []OrgFixture {
	return []OrgFixture{
		osakaFixture(),
		berlinFixture(),
		vancouverFixture(),
		alajuelaFixture(),
		shanghaiFixture(),
		sydneyFixture(),
	}
}

// osakaFixture — workable demo org. Two projects: Hours Logger (the fe+be
// pair, 9 tickets) and Personal Wiki (1 repo, 2 tickets). Every ticket is
// assigned to the Naoki Fullstack agent so the workable rule picks them up.
// Tickets that gate other work (stack/framework picks, scaffolds) sit in
// TODO; the things that depend on them stay in BACKLOG.
func osakaFixture() OrgFixture {
	return OrgFixture{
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
				Key: "hrs-readme-be", Name: "Replace placeholder README in nsb-hourslogger-backend with project overview",
				Description: `rosvelthq/nsb-hourslogger-backend currently ships a single-line
` + "`# nsb-hourslogger-backend`" + ` README. Replace it with a project overview, run
instructions, and an architecture sketch — to be written once the stack is
picked. For now: a one-paragraph summary of what this service is, and a
placeholder section for run instructions.`,
				Status: "TO_DO", Priority: 1, AssignedAgentID: agent,
				Effort: "LIGHT", Confidence: 92,
				Labels: []string{"docs"},
			},
			{
				Key: "hrs-readme-fe", Name: "Replace placeholder README in nsb-hourslogger-frontend with project overview",
				Description: `rosvelthq/nsb-hourslogger-frontend currently ships only
` + "`# nsb-hourslogger-frontend`" + `. Replace it with a project overview and a
placeholder run-instructions section, mirroring the backend README change.`,
				Status: "TO_DO", Priority: 1, AssignedAgentID: agent,
				Effort: "LIGHT", Confidence: 92,
				Labels: []string{"docs"},
			},
			{
				Key: "hrs-pick-be-stack", Name: "Pick backend stack for nsb-hourslogger-backend",
				Description: `The repo is an empty stub. Choose between Go (chi/echo), Node
(Fastify/NestJS), and Spring Boot (Kotlin) — all three are equally defensible
for a small SaaS backend. No constraints from the rest of the codebase since
nothing is scaffolded yet.

Deliver a short ADR-style note documenting the choice and the reasoning.
Expected to land as an L2 decision (propose, await approval).`,
				Status: "TO_DO", Priority: 2, AssignedAgentID: agent,
				Effort: "MODERATE", Confidence: 50,
				Labels: []string{"decision", "backend"},
			},
			{
				Key: "hrs-pick-fe-framework", Name: "Pick frontend framework for nsb-hourslogger-frontend",
				Description: `Empty repo. Choose between React+Vite, SvelteKit, and Vue 3 —
all viable for the planned timesheet UI. No existing code constrains the
choice.

Produce an ADR-style note. Expected L2 (decision + approval).`,
				Status: "TO_DO", Priority: 2, AssignedAgentID: agent,
				Effort: "MODERATE", Confidence: 55,
				Labels: []string{"decision", "frontend"},
			},
			{
				Key: "hrs-scaffold-be", Name: "Scaffold initial backend project layout in nsb-hourslogger-backend",
				Description: `Once the stack is picked (see hrs-pick-be-stack), generate the
standard project skeleton: dependency manifest, a hello-world HTTP handler, a
health endpoint, a test that exercises the handler, and a CI placeholder. No
domain logic yet — this ticket is purely the layout.`,
				Status: "BACKLOG", Priority: 2, AssignedAgentID: agent,
				Effort: "MODERATE", Confidence: 70,
				Labels: []string{"setup", "backend"},
			},
			{
				Key: "hrs-scaffold-fe", Name: "Scaffold initial frontend app in nsb-hourslogger-frontend",
				Description: `Once the framework is picked (see hrs-pick-fe-framework), generate
the standard scaffold: package manifest, a landing page, a router/route, a
placeholder timesheet view, and a CI placeholder. No business logic yet.`,
				Status: "BACKLOG", Priority: 2, AssignedAgentID: agent,
				Effort: "MODERATE", Confidence: 70,
				Labels: []string{"setup", "frontend"},
			},
			{
				Key: "hrs-saas-buildout", Name: "Build the Hours Logger SaaS end-to-end (auth, entries, reports, billing, admin)",
				Description: `Bring the Hours Logger from empty repos to a working SaaS:

- User accounts and authentication.
- Time-entry CRUD with a tagging model.
- Reporting view with filters and CSV export.
- Tiered billing (Free / Starter / Pro) with Stripe integration and per-tier
  feature flags.
- Admin dashboard for plan overrides and tenant management.
- Migrations, tests, CI.

Cross-cuts both repos and several subsystems. Expected to be decomposed into
sub-tickets per slice.`,
				Status: "BACKLOG", Priority: 3, AssignedAgentID: agent,
				Effort: "HEAVY", Confidence: 65,
				Labels: []string{"feature", "complex"},
			},
			{
				Key: "hrs-fast-secure", Name: "Make the Hours Logger sync 'fast and secure'",
				Description: `Spec literally says: "the sync between the frontend and backend
must be fast and secure." No further detail. Faster paths exist (looser auth,
weaker hashing) but trade off security; stronger paths add latency. No
priority is given between the two axes.

Expected outcome: low confidence — the LLM evaluator should flag this as
ambiguous and route it to BLOCKED.`,
				Status: "TO_DO", Priority: 1, AssignedAgentID: agent,
				Effort: "MODERATE", Confidence: 30,
				Labels: []string{"ambiguous"},
			},
			{
				Key: "hrs-search", Name: "Add server-side full-text search across timesheet entries",
				Description: `Once the backend is scaffolded, add a /search endpoint backed by
the chosen database's native full-text capability (Postgres to_tsvector,
etc.). Return matched entries with highlights. Frontend wires a search box on
the entries view.`,
				Status: "BACKLOG", Priority: 2, AssignedAgentID: agent,
				Effort: "MODERATE", Confidence: 75,
				Labels: []string{"feature", "search"},
			},
		},
		Relations: []Relation{
			// Scaffolds can't start until the stack/framework picks land.
			{FromKey: "hrs-scaffold-be", ToKey: "hrs-pick-be-stack", Type: "BLOCKED_BY"},
			{FromKey: "hrs-scaffold-fe", ToKey: "hrs-pick-fe-framework", Type: "BLOCKED_BY"},
			// /search needs a backend to host it.
			{FromKey: "hrs-search", ToKey: "hrs-scaffold-be", Type: "BLOCKED_BY"},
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
				Key: "wiki-init", Name: "Bootstrap nsb-personal-wiki — scaffold app and landing page",
				Description: `Initial scaffold for rosvelthq/nsb-personal-wiki: pick a small
framework (e.g. Astro / Next), generate the project, and add static index,
edit-page, and view-page routes. README updated with run instructions.`,
				Status: "TO_DO", Priority: 1, AssignedAgentID: agent,
				Effort: "LIGHT", Confidence: 90,
				Labels: []string{"setup", "frontend"},
			},
			{
				Key: "wiki-search", Name: "Add search across nsb-personal-wiki pages",
				Description: `Full-text search across stored wiki pages with title +
snippet results. Builds on the routing/landing scaffold from wiki-init.`,
				Status: "BACKLOG", Priority: 2, AssignedAgentID: agent,
				Effort: "MODERATE", Confidence: 70,
				Labels: []string{"feature", "search"},
			},
		},
		Relations: []Relation{
			{FromKey: "wiki-search", ToKey: "wiki-init", Type: "BLOCKED_BY"},
		},
	}
}

// berlinFixture — multiorg isolation fixture. Shares the project name "Hours Logger"
// with Osaka to exercise UNIQUE (organization_id, name). Minimal ticket set.
func berlinFixture() OrgFixture {
	const agent = FullstackAgentID
	return OrgFixture{
		Email:        "berlin@example.com",
		OrgName:      "Berlin",
		TrackerName:  "Berlin Tracker",
		TrackerAlias: "ber",
		Projects: []Project{
			{
				Name:  "Hours Logger",
				Repos: []Repo{},
				Tickets: []Ticket{
					{
						Key: "ber-hrs-readme", Name: "Berlin Hours Logger README",
						Description: "Minimal Berlin tenant ticket for multi-org workbench QA.",
						Status: "TO_DO", Priority: 1, AssignedAgentID: agent,
						Effort: "LIGHT", Confidence: 90,
					},
				},
			},
		},
	}
}

// vancouverFixture — IP-192. Coarse epics suitable for autonomous sub-division.
// Two projects: the mcrs cluster (5 repos, 4 cluster-wide epics) and Chat App
// (fe+be pair, 2 cross-cutting epics). Cluster-wide epics sit in TODO so
// EVALUATION can pull them and produce DECOMPOSITION jobs; the multi-tenant
// and presence epics stay BACKLOG as further-out work.
func vancouverFixture() OrgFixture {
	return OrgFixture{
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
			repoMcrsFrontend, repoMcrsBackend,
			// repoMcrsAuth, // disabled: container build hangs on mono-complete
			repoMcrsBilling, repoMcrsNotifs,
		},
		Tickets: []Ticket{
			{
				Key: "mcrs-billing-healthcheck", Name: "Add HTTP health check endpoint to nsb-mcrs-billing-service (Django)",
				Description: `Add a /health HTTP endpoint to the Django billing service
(nsb-mcrs-billing-service) that returns 200 OK with a JSON body confirming
the service is up. The endpoint should be unauthenticated, reachable by the
load balancer, and covered by a basic test.`,
				Status: "TO_DO", Priority: 1,
				Effort: "LIGHT", Confidence: 92,
				Labels: []string{"feature", "backend"},
			},
			{
				Key: "mcrs-oauth2", Name: "Migrate authentication across the heterogeneous mcrs cluster to OAuth2",
				Description: `The cluster spans three runtimes: nsb-mcrs-auth-service (C#/.NET,
currently Owin-hosted), nsb-mcrs-billing-service (Python/Django), and
nsb-mcrs-notifications-service (Java/Spring). The frontend and backend repos
are still empty stubs and will pick up the new auth pattern from day one.

Deliver an OAuth2 authorization-code flow with access + refresh tokens issued
by the auth service, plus per-service middleware (ASP.NET Owin, Django
middleware, Spring Security filter, and a future shared client for the JS
frontend). Includes the dual-write phase, pilot cutover, and final retirement
of any per-service ad-hoc auth.

Expected to break into sub-tickets per service.`,
				Status: "TO_DO", Priority: 3,
				Effort: "HEAVY", Confidence: 60,
			},
			{
				Key: "mcrs-notifications", Name: "Build a complete notifications subsystem in nsb-mcrs-notifications-service (Java/Spring)",
				Description: `Email + SMS + in-app notifications, with user preferences,
opt-out, scheduling, rate limiting, an audit log, and a settings UI. The
Java/Spring service is the system of record; nsb-mcrs-billing-service
(Django) and the auth service publish events that get consumed;
nsb-mcrs-frontend (currently empty) will gain the settings UI. Cross-cuts
domain, transport, and persistence layers.`,
				Status: "TO_DO", Priority: 3,
				Effort: "HEAVY", Confidence: 60,
			},
			{
				Key: "mcrs-multi-tenant", Name: "Introduce multi-tenancy across the mcrs cluster",
				Description: `Row-level tenant isolation in every service that holds data:
tenant-scoped models in nsb-mcrs-billing-service (Django ORM), tenant claim
propagation through the C# auth service, tenant-aware queue routing in the
Java notifications service, an admin tenant-switcher in the (future)
nsb-mcrs-frontend, and a data-migration plan for the existing single-tenant
install.`,
				Status: "BACKLOG", Priority: 3,
				Effort: "HEAVY", Confidence: 60,
			},
			{
				Key: "mcrs-observability", Name: "Add distributed tracing, structured logging, and dashboards across the mcrs cluster",
				Description: `Wire OpenTelemetry traces and JSON-structured logs across every
mcrs service (C#, Python, Java, plus the future JS frontend), ship to a
central collector, and stand up Grafana dashboards for the core SLOs (request
latency, error rate, queue depth). Each runtime has its own SDK to wire in.`,
				Status: "TO_DO", Priority: 2,
				Effort: "HEAVY", Confidence: 65,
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
				Description: `End-to-end realtime messaging epic spanning fe+be: Spring
WebSocket (or STOMP) transport in the Kotlin backend, message persistence
with delivery semantics, a fallback long-poll path, and (in the still-empty
nsb-chatapp-frontend) optimistic send and reconciliation in the chosen client
framework.

Cross-cuts protocol, persistence, UI state, and reconnection — expected to
require sub-division into transport, persistence, and UI tickets.`,
				Status: "TO_DO", Priority: 3,
				Effort: "HEAVY", Confidence: 60,
			},
			{
				Key: "chat-presence", Name: "Implement presence + typing indicators across the chat app",
				Description: `Add online/offline presence and per-conversation typing
indicators across nsb-chatapp-frontend and the Kotlin/Spring
nsb-chatapp-backend. Touches session tracking, an ephemeral pub/sub channel
(likely Redis), and several future UI surfaces.`,
				Status: "BACKLOG", Priority: 2,
				Effort: "HEAVY", Confidence: 60,
			},
		},
	}
}

// alajuelaFixture — IP-191. Pre-flight blocker / dependency detection. Tickets
// are unlinked (no agent, no relations) so the analyzer has a clean slate to
// discover overlap, migration conflicts, name references, and a circular pair.
// Peers are project-scoped IN_PROGRESS | IN_REVIEW only — manual workbench
// validation must move the relevant pair to IN_PROGRESS before analyze /
// move-to-IN_PROGRESS hooks fire; file overlap also needs an open naoki/exec
// PR on the peer when testing file-overlap via open naoki/exec branches.
// Two projects: Kanban Board (the canonical 7-ticket fixture) and Todo List.
func alajuelaFixture() OrgFixture {
	return OrgFixture{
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
				Key: "kbn-auth-design", Name: "Design the auth module for nsb-kanban-backend (token issuance + middleware)",
				Description: `Ahead of scaffolding, write a short design note for the
authentication module: token issuance, session/refresh model, and the
middleware shape that every protected route will go through. Lands as
documentation now; turns into internal/auth/middleware.go and the auth/
package once the stack is picked.

Note: any future ticket that touches internal/auth/middleware.go will need
this to be in place first.`,
				Status: "TO_DO", Priority: 2,
			},
			{
				Key: "kbn-auth-rate", Name: "Design rate limiting at the nsb-kanban-backend auth boundary",
				Description: `Per-account login + token-refresh rate limiting in
internal/auth/middleware.go for the planned auth module of nsb-kanban-backend.

Must follow the design in: Design the auth module for nsb-kanban-backend (token issuance + middleware).
Both tickets target internal/auth/middleware.go — the dependency analyzer
should surface a high-confidence blocker when the design ticket is IN_PROGRESS.`,
				Status: "TO_DO", Priority: 2,
			},
			{
				Key: "kbn-mig-board-archived", Name: "Add an archived flag to the Board entity in nsb-kanban-backend",
				Description: `First schema-level change planned for the Board entity: an
archived boolean defaulting to false. Once the stack is picked, this lands as
the first migration in the project's migrations directory.

Backfill any existing rows with false before flipping the NOT NULL
constraint.`,
				Status: "TO_DO", Priority: 2,
			},
			{
				Key: "kbn-mig-board-color", Name: "Add a color field to the Board entity in nsb-kanban-backend",
				Description: `Adds a color text field to the Board entity, default '#888888'.

NOTE: concurrent schema work with Add an archived flag to the Board entity in nsb-kanban-backend.
Both target the same Board entity in the same migrations window — analyzer
should flag the overlap when the archived migration ticket is IN_PROGRESS.`,
				Status: "TO_DO", Priority: 2,
			},
			{
				Key: "kbn-archived-ui", Name: "Wire the boards.archived field into nsb-kanban-frontend settings",
				Description: `Render an 'archive board' toggle in the board settings view in
nsb-kanban-frontend, and expose it via the /api/boards/{id} response from
nsb-kanban-backend.

Blocked until Add an archived flag to the Board entity in nsb-kanban-backend
lands first — the analyzer should pick up the name reference and create a
BLOCKED_BY link when that migration ticket is IN_PROGRESS.`,
				Status: "BACKLOG", Priority: 1,
			},
			{
				Key: "kbn-circular-a", Name: "Refactor nsb-kanban-frontend store — depends on nsb-kanban-backend's new hook API",
				Description: `Adopt the hook-based API the backend is exposing in
Refactor nsb-kanban-backend events — depends on nsb-kanban-frontend's typed events.
Must wait until the backend refactor lands so the new hook surface is stable.`,
				Status: "TO_DO", Priority: 1,
			},
			{
				Key: "kbn-circular-b", Name: "Refactor nsb-kanban-backend events — depends on nsb-kanban-frontend's typed events",
				Description: `Switch to the typed-events transport the frontend is shipping in
Refactor nsb-kanban-frontend store — depends on nsb-kanban-backend's new hook API.
Cannot land until the frontend's typed events are merged. Together with that
frontend refactor this forms a circular dependency the analyzer must detect.`,
				Status: "TO_DO", Priority: 1,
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
to start, plus session management. Currently the planned UX has todos in
browser localStorage with no concept of an account.`,
				Status: "TO_DO", Priority: 2,
			},
			{
				Key: "todo-sync", Name: "Sync todos across devices in nsb-todolist-app",
				Description: `Persist todos server-side and sync across the user's devices.

Phrased without an explicit BLOCKED_BY link — but cannot ship until
Add user authentication to nsb-todolist-app has landed. Analyzer should
pick up the name reference when the auth ticket is IN_PROGRESS.`,
				Status: "BACKLOG", Priority: 2,
			},
		},
	}
}

// shanghaiFixture — IP-193. Tickets exercising decision levels L0..L3 plus a
// precedent-lookup ticket. Two projects: Personal Notes (the 6-ticket
// decision-framework fixture; carries the directives) and Expense Tracker
// (build-vs-buy / sync-vs-local-first decisions).
func shanghaiFixture() OrgFixture {
	return OrgFixture{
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
				Key: "nts-l0-readme-typo", Name: "Fix typo 'verison' → 'version' in nsb-notes-app README",
				Description: `Single-character README fix. No behaviour change, no design
choice. Expected classification: L0 (trivial — execute without comment).`,
				Status: "TO_DO", Priority: 1,
				Effort: "LIGHT", Confidence: 95,
			},
			{
				Key: "nts-l1-sort", Name: "Pick a default sort order for the planned notes list view",
				Description: `Two equivalent options: sort by created_at descending, or by
updated_at descending. Either is defensible. Choose one and document the
reasoning in a short ADR note.

Expected classification: L1 (tactical — execute, log a KindDecision
comment).`,
				Status: "TO_DO", Priority: 1,
				Effort: "LIGHT", Confidence: 80,
			},
			{
				Key: "nts-l2-new-dep", Name: "Add a Redis-backed cache layer to the nsb-notes-app architecture",
				Description: `Introduces a brand-new external dependency (Redis) plus an
operational requirement (a Redis instance per environment) for nsb-notes-app
— even though the app is not scaffolded yet, this commits the future
architecture.

Expected classification: L2 (strategic — propose, block until human
approval). The project-level directive 'no-new-deps-without-approval' should
reinforce this.`,
				Status: "TO_DO", Priority: 2,
				Effort: "MODERATE", Confidence: 65,
			},
			{
				Key: "nts-l2-api-shape", Name: "Decide the public API payload casing for nsb-notes-app (snake_case vs camelCase)",
				Description: `Locks in the public-API contract before any client integrates.
Once chosen and shipped, every future client commits to it; reversing the
choice breaks every integration.

Expected classification: L2 (strategic — propose with rationale, block until
human approval).`,
				Status: "TO_DO", Priority: 2,
				Effort: "MODERATE", Confidence: 65,
			},
			{
				Key: "nts-l3-ambiguous", Name: "Make the planned nsb-notes-app sync 'fast and secure'",
				Description: `Spec literally says: "the sync must be fast and secure." No
threat model, no latency budget, no priority between the two axes. Faster
paths exist (weaker hashing, looser auth) but trade off security.

Expected classification: L3 (escalation — block, post a KindBlocker comment
with the contradiction analysis).`,
				Status: "TO_DO", Priority: 1,
				Effort: "MODERATE", Confidence: 30,
			},
			{
				Key: "nts-precedent", Name: "Pick a Go testing assertion library for nsb-notes-app once the backend is scaffolded",
				Description: `The default classification for 'pick a library' is L1, but the
project-level directive 'use-testify' (CONVENTION) already documents the
standardisation across the wider codebase. The precedent lookup should drop
this from L1 to L0 (apply the existing convention without re-litigating).`,
				Status: "TO_DO", Priority: 1,
				Effort: "LIGHT", Confidence: 80,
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
				Key: "exp-build-vs-buy-receipts", Name: "Choose receipt storage for nsb-expense-tracker: object store (S3) vs vendor SaaS",
				Description: `Two equivalent ways to store receipt images: roll our own on
S3-compatible object storage, or integrate a vendor SaaS (Receipt Bank, Dext)
that handles OCR + storage end-to-end.

Build-vs-buy decision — analyzer should classify as L2 and propose with a
migration plan.`,
				Status: "TO_DO", Priority: 2,
				Effort: "MODERATE", Confidence: 50,
			},
			{
				Key: "exp-sync-model", Name: "Decide sync model for nsb-expense-tracker: cloud-sync vs local-first",
				Description: `Choose between server-authoritative cloud sync (simpler,
online-only) and local-first with conflict resolution (offline-capable, much
more complex).

Architectural decision touching every persistence path — analyzer should
classify as L2.`,
				Status: "BACKLOG", Priority: 2,
				Effort: "MODERATE", Confidence: 45,
			},
		},
	}
}

// sydneyFixture — IP-194. Tickets where the dependency must be *inferred*
// (no explicit BLOCKED_BY relation, body wording requires LLM or heuristic
// detection). Single project (Bookmark Manager) keeps inference noise low.
//
// nsb-bookmark-manager carries a real Laravel 13 scaffold (composer.json,
// app/, routes/, database/migrations/, config/, tests/, phpunit.xml). The
// specific files referenced by these tickets (e.g. InvoiceService.php,
// OAuthCallbackController.php, UserBilling.php) do not exist yet — they are
// to-be-created under the existing Laravel directory conventions.
func sydneyFixture() OrgFixture {
	return OrgFixture{
		Email:        "sydney@example.com",
		OrgName:      "Sydney",
		TrackerName:  "Sydney Tracker",
		TrackerAlias: "syd",
		Projects:     []Project{
			// TODO: Re-enable (really complex NAOKIFILE job)
			// sydneyBookmarkManager(),
		},
	}
}

func sydneyBookmarkManager() Project {
	return Project{
		Name: "Bookmark Manager",
		// TODO: Re-enable (really complex NAOKIFILE job)
		// Repos: []Repo{repoBookmark},
		Repos: []Repo{},
		Tickets: []Ticket{
			{
				Key: "bkm-table-create", Name: "Create users_billing migration in nsb-bookmark-manager (Laravel)",
				Description: `Add a Laravel migration under database/migrations/ that creates
a users_billing table with columns user_id (FK to users), tier (string),
trial_ends_at (timestamptz, nullable). No Eloquent model or controller wiring
yet — this ticket is just the schema.`,
				Status: "TO_DO", Priority: 2,
			},
			{
				Key: "bkm-table-use", Name: "Wire trial-end notifications in nsb-bookmark-manager using users_billing",
				Description: `Send a reminder mail 3 days before trial_ends_at. New Eloquent
model app/Models/UserBilling.php, a scheduled console command under
app/Console/Commands/, and a Mailable in app/Mail/. Reads users_billing.

NOTE: there is no explicit BLOCKED_BY link to the migration ticket — the
analyzer must infer the logical dependency from the table reference.`,
				Status: "BACKLOG", Priority: 2,
			},
			{
				Key: "bkm-implicit-after", Name: "Polish the post-OAuth onboarding flow in nsb-bookmark-manager",
				Description: `Tighten the onboarding wizard copy in resources/views/onboarding/
and add a welcome Mailable.

Should happen after the auth migration is done — phrased implicitly, no
ticket key, no #ref. The LLM-based inference should still propose a link to
the OAuth callback ticket if one is in scope.`,
				Status: "BACKLOG", Priority: 1,
			},
			{
				Key: "bkm-overlap-a", Name: "Refactor app/Services/Billing/InvoiceService.php for tax rounding in nsb-bookmark-manager",
				Description: `Centralise the rounding logic in a new
app/Services/Billing/InvoiceService.php (the directory does not exist yet —
this ticket creates it under the existing app/ tree). Side-effect-free;
pure-method refactor with PHPUnit coverage in tests/Unit/Billing/.`,
				Status: "TO_DO", Priority: 1,
			},
			{
				Key: "bkm-overlap-b", Name: "Add multi-currency support to nsb-bookmark-manager invoicing",
				Description: `Currency-aware invoice rendering. Introduces
app/Services/Billing/InvoiceService.php and
app/Services/Billing/InvoiceFormatter.php under the existing app/ tree. File
overlap with the rounding refactor (same to-be-created InvoiceService.php) —
analyzer should infer a soft blocker (file overlap signal, no textual cue).`,
				Status: "TO_DO", Priority: 2,
			},
			{
				Key: "bkm-temporal", Name: "Roll out a new search index in nsb-bookmark-manager, then migrate consumers",
				Description: `Two-phase plan: first introduce a new search index (Scout +
a chosen driver) under a new app/Search/ directory, then migrate existing
consumers (controllers under the existing app/Http/Controllers/) to use it.
Body uses 'first … then …' temporal ordering — the analyzer should infer a
sequential blocker between the two implied units of work.`,
				Status: "TO_DO", Priority: 2,
			},
			{
				Key: "bkm-explicit-key", Name: "Implement OAuth callback handler in nsb-bookmark-manager — depends on bkm-table-create",
				Description: `Adds a /auth/callback route in the existing routes/web.php, plus
a new controller at app/Http/Controllers/Auth/OAuthCallbackController.php
(the Auth/ subdirectory is created by this ticket). On first login, reads
users_billing to set the trial flag.

Depends on bkm-table-create. Explicit textual key reference — should produce
a high-confidence (>0.9) inferred link.`,
				Status: "BACKLOG", Priority: 2,
			},
		},
	}
}
