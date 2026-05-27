/** Dev/workbench labels for ticket job update actions (fallback to formatted key). */
const ACTION_LABELS: Record<string, string> = {
  resolving_topology: "Resolving topology",
  preparing_workspaces: "Preparing workspaces",
  resolving_workspaces: "Resolving workspaces",
  opening_attempt: "Opening attempt",
  booting_workspaces: "Booting workspaces",
  running_setup: "Running setup",
  entering_agent_loop: "Agent loop",
  agent_turn: "Agent turn",
  capturing_changes: "Capturing changes",
  pushing_changes: "Pushing changes",
  loading_context: "Loading context",
  loading_pull_request: "Loading pull request",
  applying_results: "Applying results",
  publishing_result: "Publishing result",
};

export function ticketJobActionLabel(action: string): string {
  if (ACTION_LABELS[action]) {
    return ACTION_LABELS[action];
  }
  return action.replace(/_/g, " ");
}

export function ticketJobKindLabel(jobKind: string): string {
  return jobKind.replace(/_/g, " ").toLowerCase();
}
