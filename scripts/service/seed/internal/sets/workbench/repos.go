package workbench

// The 16 sandbox repos under the rosvelthq GitHub installation. The
// repository_rid values are GitHub's numeric repo ids; they are stable
// because the repos are owned by us and will not be renamed/recreated.
// full_name is the "owner/name" GitHub returns at lookup time — pinned here
// so the seeder can populate vcs_repository_links rows without round-tripping
// to the GitHub API.
//
// Org fixtures get a *disjoint* slice of this inventory so two organizations are
// never linked to the same physical repo. In production the lock_key on an
// EVALUATION job is `project:<id>` — it serializes per project, not per repo
// — so two org fixtures sharing a repo would race on the same workspace dir and
// branch namespace. Each fixture project pulls a coherent bundle (a
// frontend+backend pair, the mcrs microservice cluster, or a single
// standalone app); not every repo is consumed — the unused ones are spare
// inventory available for future org fixtures without renumbering.
var (
	repoTodolist       = Repo{RepositoryRID: 1221101781, FullName: "rosvelthq/nsb-todolist-app"}
	repoNotes          = Repo{RepositoryRID: 1221103856, FullName: "rosvelthq/nsb-notes-app"}
	repoBookmark       = Repo{RepositoryRID: 1221104039, FullName: "rosvelthq/nsb-bookmark-manager"}
	repoWiki           = Repo{RepositoryRID: 1221104129, FullName: "rosvelthq/nsb-personal-wiki"}
	repoExpense        = Repo{RepositoryRID: 1221104238, FullName: "rosvelthq/nsb-expense-tracker"}
	repoHoursFrontend  = Repo{RepositoryRID: 1221104484, FullName: "rosvelthq/nsb-hourslogger-frontend"}
	repoHoursBackend   = Repo{RepositoryRID: 1221104563, FullName: "rosvelthq/nsb-hourslogger-backend"}
	repoChatFrontend   = Repo{RepositoryRID: 1221104627, FullName: "rosvelthq/nsb-chatapp-frontend"}
	repoChatBackend    = Repo{RepositoryRID: 1221104694, FullName: "rosvelthq/nsb-chatapp-backend"}
	repoKanbanFrontend = Repo{RepositoryRID: 1221104744, FullName: "rosvelthq/nsb-kanban-frontend"}
	repoKanbanBackend  = Repo{RepositoryRID: 1221104835, FullName: "rosvelthq/nsb-kanban-backend"}
	repoMcrsFrontend   = Repo{RepositoryRID: 1221105586, FullName: "rosvelthq/nsb-mcrs-frontend"}
	repoMcrsBackend    = Repo{RepositoryRID: 1221105663, FullName: "rosvelthq/nsb-mcrs-backend"}
	// repoMcrsAuth = Repo{RepositoryRID: 1221105739, FullName: "rosvelthq/nsb-mcrs-auth-service"} // disabled: container build hangs
	repoMcrsBilling = Repo{RepositoryRID: 1221105798, FullName: "rosvelthq/nsb-mcrs-billing-service"}
	repoMcrsNotifs  = Repo{RepositoryRID: 1221105963, FullName: "rosvelthq/nsb-mcrs-notifications-service"}
)
