// Presentation metadata for assistant tool calls. The backend streams raw tool
// names (e.g. "naoki_create_ticket"); this maps them to a human label and a
// kind so the chat UI can show what the assistant is doing and flag mutations.

export type ChatToolKind = "read" | "write" | "destructive";

type ChatToolMeta = {
  label: string;
  kind: ChatToolKind;
};

const TOOL_META: Record<string, ChatToolMeta> = {
  // Reads
  naoki_get_ticket: { label: "Read ticket", kind: "read" },
  naoki_list_tickets: { label: "List tickets", kind: "read" },
  naoki_list_threads: { label: "List threads", kind: "read" },
  naoki_get_thread: { label: "Read thread", kind: "read" },
  naoki_list_relations: { label: "List relations", kind: "read" },
  naoki_list_activity: { label: "List activity", kind: "read" },
  naoki_list_projects: { label: "List projects", kind: "read" },
  naoki_list_agents: { label: "List agents", kind: "read" },
  naoki_list_directives: { label: "List directives", kind: "read" },
  naoki_search_templates: { label: "Search templates", kind: "read" },
  web_search: { label: "Search the web", kind: "read" },

  // Writes
  naoki_create_ticket: { label: "Create ticket", kind: "write" },
  naoki_update_ticket: { label: "Update ticket", kind: "write" },
  naoki_transition_ticket: { label: "Change ticket status", kind: "write" },
  naoki_create_project: { label: "Create project", kind: "write" },
  naoki_update_project: { label: "Update project", kind: "write" },
  naoki_create_project_from_template: { label: "Create project from template", kind: "write" },
  naoki_create_project_from_repository: { label: "Create project from repository", kind: "write" },
  naoki_connect_github: { label: "Connect GitHub", kind: "write" },
  naoki_list_github_installations: { label: "List GitHub installations", kind: "read" },
  naoki_list_github_repositories: { label: "List GitHub repositories", kind: "read" },
  naoki_create_agent: { label: "Create agent", kind: "write" },
  naoki_update_agent: { label: "Update agent", kind: "write" },
  naoki_link_agent_skill: { label: "Link skill to agent", kind: "write" },
  naoki_unlink_agent_skill: { label: "Unlink skill from agent", kind: "write" },
  naoki_create_directive: { label: "Create directive", kind: "write" },
  naoki_update_directive: { label: "Update directive", kind: "write" },

  naoki_ask_user: { label: "Ask you", kind: "write" },
  naoki_enable_workspace: { label: "Enable workspace", kind: "write" },
  naoki_refresh_session_summary: { label: "Update session title", kind: "write" },
  write_file: { label: "Write file", kind: "write" },
  read_file: { label: "Read file", kind: "read" },
  edit_file: { label: "Edit file", kind: "write" },
  apply_patch: { label: "Apply patch", kind: "write" },
  list_dir: { label: "List directory", kind: "read" },
  find_files: { label: "Find files", kind: "read" },
  grep: { label: "Search in files", kind: "read" },
  shell_run: { label: "Run shell", kind: "write" },
  git_status: { label: "Git status", kind: "read" },
  git_diff: { label: "Git diff", kind: "read" },
  git_log: { label: "Git log", kind: "read" },
  git_commit: { label: "Git commit", kind: "write" },

  // Destructive
  naoki_delete_ticket: { label: "Delete ticket", kind: "destructive" },
  naoki_delete_project: { label: "Delete project", kind: "destructive" },
  naoki_delete_agent: { label: "Delete agent", kind: "destructive" },
  naoki_delete_directive: { label: "Delete directive", kind: "destructive" },
};

/** prettify falls back for unknown/new tools: "naoki_do_thing" → "Do thing". */
function prettify(name: string): string {
  const cleaned = name.replace(/^naoki_/, "").replace(/_/g, " ").trim();
  if (!cleaned) {
    return name;
  }
  return cleaned.charAt(0).toUpperCase() + cleaned.slice(1);
}

export function chatToolLabel(name: string): string {
  return TOOL_META[name]?.label ?? prettify(name);
}

export function chatToolKind(name: string): ChatToolKind {
  return TOOL_META[name]?.kind ?? "write";
}
