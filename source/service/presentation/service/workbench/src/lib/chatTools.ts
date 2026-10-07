// Presentation metadata for assistant tool calls. The backend streams raw tool
// names (e.g. "naoki_create_ticket"); this maps them to a human label and a
// kind so the chat UI can show what the assistant is doing and flag mutations.
//
// Covers the union of the three chat surfaces: assistant chat
// (send_message_execute.go toolset), session chat (sessionagent/svc_tools.go)
// and agentic chat (agenticagent/svc_tools.go). A tool missing here still
// renders — see prettify — but as a generic write, so reads look like mutations
// and deletes lose their warning styling. Keep it in step with those three.

export type ChatToolKind = "read" | "write" | "destructive";

type ChatToolMeta = {
  label: string;
  kind: ChatToolKind;
};

const TOOL_META: Record<string, ChatToolMeta> = {
  // Domain reads
  naoki_get_ticket: { label: "Read ticket", kind: "read" },
  naoki_list_tickets: { label: "List tickets", kind: "read" },
  naoki_status: { label: "Check status", kind: "read" },
  naoki_list_threads: { label: "List threads", kind: "read" },
  naoki_get_thread: { label: "Read thread", kind: "read" },
  naoki_list_relations: { label: "List relations", kind: "read" },
  naoki_list_activity: { label: "List activity", kind: "read" },

  // Tickets
  naoki_create_ticket: { label: "Create ticket", kind: "write" },
  naoki_update_ticket: { label: "Update ticket", kind: "write" },
  naoki_transition_ticket: { label: "Change ticket status", kind: "write" },
  naoki_delete_ticket: { label: "Delete ticket", kind: "destructive" },

  // Projects, templates and repos
  naoki_create_project: { label: "Create project", kind: "write" },
  naoki_update_project: { label: "Update project", kind: "write" },
  naoki_delete_project: { label: "Delete project", kind: "destructive" },
  naoki_list_projects: { label: "List projects", kind: "read" },
  naoki_search_templates: { label: "Search templates", kind: "read" },
  naoki_add_template_repo_to_project: { label: "Add template repo to project", kind: "write" },
  naoki_create_project_from_repository: { label: "Create project from repository", kind: "write" },
  naoki_list_project_repos: { label: "List project repos", kind: "read" },
  naoki_link_repo_to_project: { label: "Link repo to project", kind: "write" },

  // GitHub
  naoki_connect_github: { label: "Connect GitHub", kind: "write" },
  naoki_list_github_installations: { label: "List GitHub installations", kind: "read" },
  naoki_list_github_repositories: { label: "List GitHub repositories", kind: "read" },

  // Agents, skills and directives
  naoki_create_agent: { label: "Create agent", kind: "write" },
  naoki_update_agent: { label: "Update agent", kind: "write" },
  naoki_delete_agent: { label: "Delete agent", kind: "destructive" },
  naoki_list_agents: { label: "List agents", kind: "read" },
  naoki_link_agent_skill: { label: "Link skill to agent", kind: "write" },
  naoki_unlink_agent_skill: { label: "Unlink skill from agent", kind: "write" },
  naoki_create_skill: { label: "Create skill", kind: "write" },
  naoki_update_skill: { label: "Update skill", kind: "write" },
  naoki_delete_skill: { label: "Delete skill", kind: "destructive" },
  naoki_list_skills: { label: "List skills", kind: "read" },
  naoki_create_directive: { label: "Create directive", kind: "write" },
  naoki_update_directive: { label: "Update directive", kind: "write" },
  naoki_delete_directive: { label: "Delete directive", kind: "destructive" },
  naoki_list_directives: { label: "List directives", kind: "read" },

  // MCP catalog
  naoki_list_mcp_servers: { label: "List MCP servers", kind: "read" },
  naoki_configure_mcp_server: { label: "Configure MCP server", kind: "write" },
  naoki_delete_mcp_server: { label: "Delete MCP server", kind: "destructive" },
  naoki_link_mcp_server: { label: "Link MCP server", kind: "write" },
  naoki_unlink_mcp_server: { label: "Unlink MCP server", kind: "write" },
  naoki_connect_mcp_server: { label: "Connect MCP server", kind: "write" },

  // MCP meta-tools (calling into a connected server)
  mcp_list_servers: { label: "List connected servers", kind: "read" },
  mcp_list_tools: { label: "List server tools", kind: "read" },
  mcp_call_tool: { label: "Call server tool", kind: "write" },

  // Plan and canvases
  naoki_choose_design_style: { label: "Choose design style", kind: "write" },
  naoki_plan_backlog: { label: "Plan backlog", kind: "write" },
  naoki_create_project_from_plan: { label: "Create project from plan", kind: "write" },
  naoki_show_design_canvas: { label: "Show design canvas", kind: "write" },
  naoki_show_backend_canvas: { label: "Show backend canvas", kind: "write" },
  naoki_show_web_research: { label: "Show web research", kind: "write" },

  // Web
  web_search: { label: "Search the web", kind: "read" },
  web_fetch: { label: "Fetch a page", kind: "read" },

  // Workspace filesystem
  read_file: { label: "Read file", kind: "read" },
  write_file: { label: "Write file", kind: "write" },
  edit_file: { label: "Edit file", kind: "write" },
  apply_patch: { label: "Apply patch", kind: "write" },
  list_dir: { label: "List directory", kind: "read" },
  find_files: { label: "Find files", kind: "read" },
  grep: { label: "Search in files", kind: "read" },

  // Workspace shell
  shell_run: { label: "Run shell", kind: "write" },
  shell_process_start: { label: "Start process", kind: "write" },
  shell_process_list: { label: "List processes", kind: "read" },
  shell_process_logs: { label: "Read process logs", kind: "read" },
  shell_process_stop: { label: "Stop process", kind: "write" },

  // Workspace git
  git_status: { label: "Git status", kind: "read" },
  git_diff: { label: "Git diff", kind: "read" },
  git_log: { label: "Git log", kind: "read" },
  git_commit: { label: "Git commit", kind: "write" },

  // NAOKIFILE
  validate_workspace_naokifile: { label: "Validate NAOKIFILE", kind: "read" },
  test_workspace_naokifile: { label: "Test NAOKIFILE", kind: "read" },

  // Session lifecycle and interaction
  naoki_enable_workspace: { label: "Enable workspace", kind: "write" },
  naoki_refresh_session_summary: { label: "Update session title", kind: "write" },
  naoki_ask_user: { label: "Ask you", kind: "write" },
  done: { label: "Finish", kind: "write" },

  // Pipeline dispatch
  naoki_trigger_execution: { label: "Trigger execution", kind: "write" },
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
