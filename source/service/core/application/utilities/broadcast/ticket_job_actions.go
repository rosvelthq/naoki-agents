package broadcast

const (
	ActionResolvingTopology   = "resolving_topology"
	ActionPreparingWorkspaces = "preparing_workspaces"
	ActionResolvingWorkspaces = "resolving_workspaces"
	ActionOpeningAttempt      = "opening_attempt"
	ActionBootingWorkspaces   = "booting_workspaces"
	ActionRunningSetup        = "running_setup"
	ActionEnteringAgentLoop   = "entering_agent_loop"
	ActionAgentTurn           = "agent_turn"
	ActionCapturingChanges    = "capturing_changes"
	ActionPushingChanges      = "pushing_changes"
	ActionLoadingContext      = "loading_context"
	ActionLoadingPullRequest  = "loading_pull_request"
	ActionApplyingResults     = "applying_results"
	ActionPublishingResult    = "publishing_result"
)
