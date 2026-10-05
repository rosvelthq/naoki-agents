export type Chunk<T> = {
  offset: number;
  limit: number;
  total: number;
  items: T[];
};

export type TrackerRow = {
  id: string;
  name: string;
  alias: string;
  integration: string;
};

export type TicketSummaryRow = {
  id: string;
  name: string;
  kind?: string;
  status: string;
  subStatus: string;
  agentic?: string | null;
  priority: number;
  confidence?: number | null;
  complexity?: string | null;
};

export type TicketDetail = {
  id: string;
  name: string;
  description: string;
  kind?: string;
  status: string;
  subStatus: string;
  agentic?: string | null;
  priority: number;
  /** ISO timestamps from the API (optional for older mocks). */
  createdAt?: string;
  updatedAt?: string;
  confidence?: number;
  complexity?: string;
  dueDate?: string;
  assignedAgentId?: string | null;
  /** Account IDs of people (project members) assigned to the ticket. */
  assignedMemberIds?: string[];
  /** Boot/resolve value bucket (development|preview|production). */
  activeValueTarget?: string;
  /** Boot run mode (run|build_start). */
  activeRunMode?: string;
};

/** Ticket thread (e.g. DISCUSSION, CHAT). */
export type TicketThread = {
  id: string;
  type: string;
};

/** Message in a ticket thread. */
export type TicketMessage = {
  id: string;
  /** /v2 transcript cursor; absent only for legacy /v1 readers. */
  position?: number;
  author: string;
  /** Human-facing body (never a JSON envelope). */
  message: string;
  createdAt: string;
  /** Present when this message is a one-level reply. */
  parentMessageId?: string;
  /** Set when author is AGENT — which org_agent wrote the message. */
  agentId?: string;
  /** Typed row shape after message normalize. */
  kind?: "prose" | "assistant" | "tool_result";
  toolCallId?: string;
  toolName?: string;
  toolCalls?: Array<{
    id: string;
    name: string;
    humanPreview?: string;
    position: number;
    interaction?: {
      kind: "confirm" | "choice";
      question: string;
      options?: string[];
      allowCustom: boolean;
    };
  }>;
  /**
   * Agentic attention marker. TURN = show by default; LOOP = intermediate
   * tool/work steps, collapsed in the discussion UI.
   */
  significance?: "TURN" | "LOOP";
  attachments?: Array<{
    objectId: string;
    contentType: string;
    purpose?: string;
    signedUrl?: string;
  }>;
};

/** Ticket relation edge (from → to with a type). */
export type TicketRelation = {
  id: string;
  fromTicketId: string;
  toTicketId: string;
  type: string;
};

/** Append-only row from `tkt_events`. */
export type TicketEventRow = {
  id: string;
  ticketId?: string;
  jobId?: string | null;
  kind: string;
  status: string;
  payload?: unknown;
  createdAt: string;
};

export type GetProjectPayload = {
  id: string;
  name: string;
};

export type AgentRow = {
  id: string;
  organizationId: string;
  name: string;
  description: string;
  status: string;
  createdAt: string;
  updatedAt: string;
};

export type AgentDetail = AgentRow & {
  skillIds: string[];
};

export type SkillRow = {
  id: string;
  organizationId: string;
  name: string;
  description: string;
  content: string;
  createdAt: string;
  updatedAt: string;
};

export type DirectiveRel = {
  agents: string[];
  projects: string[];
  repositories: string[];
  globs: string[];
  jobKinds: string[];
};

export type OrgDirectiveRow = {
  id: string;
  organizationId: string;
  kind: string;
  name: string;
  description: string;
  content: string;
  rel: DirectiveRel;
  createdAt: string;
  updatedAt: string;
};

export const DIRECTIVE_KINDS = [
  "COMMAND",
  "CONVENTION",
  "RULE",
  "WORKFLOW",
  "GUIDE",
] as const;

export const AGENT_STATUSES = ["ACTIVE", "DISABLED"] as const;

export const JOB_KINDS = [
  "TICKETS_EVALUATION",
  "DECOMPOSITION",
  "TICKETS_EXECUTION",
  "CODE_REVIEW",
  "NAOKIFILE_EVALUATION",
  "REPOSITORY_INITIALIZATION",
  "SEND_EMAIL",
] as const;

export type OrgRow = {
  id: string;
  name: string;
  namespace: string;
  creatorAccountId: string;
};

export type OrgMemberRow = {
  id: string;
  accountId: string;
  organizationId: string;
  isOrganizationOwner: boolean;
  roleId?: string;
  status: string;
  /** Short-lived signed URL to the member's avatar, embedded in the list (D-27). */
  avatarSignedUrl?: string;
};

export type ProjectMemberRow = {
  id: string;
  projectId: string;
  accountId: string;
  roleId: string;
};

export type PermissionRow = {
  id: string;
  resource: string;
  action: string;
  description: string;
};

export type OrgRoleRow = {
  id: string;
  name: string;
  description: string;
  permissions: PermissionRow[];
};

export type ProjectRoleRow = {
  id: string;
  name: string;
  description: string;
  permissions: PermissionRow[];
};

// #39 — Template marketplace.
export type TemplateRow = {
  id: string;
  package_id: string;
  version: number;
  name: string;
  description: string;
  naokifile: string;
  published_at?: string;
  deprecated_at?: string;
};

// GitHub App installation (shared across OAuth page and repo creation).
export type InstallationRow = {
  external_id: string;
  account_id: number;
  account_login: string;
  account_type: string;
  status: string;
};

// Linked repository (shared across OAuth page and project detail).
export type RepoLinkRow = {
  id: string;
  project_id: string;
  installation_id: string;
  provider: string;
  /** Naoki UUID of vcs_repositories — path key for /repositories/{id}/variables. */
  repository_id: string;
  repo_id: number;
  repo_full_name: string;
  default_branch: string;
  created_by_user_id: string;
  created_at: string;
  naokifile_status?: string;
  naokifile_error?: string | null;
  naokifile_evaluated_at?: string | null;
};

export type ProjectActiveJobRow = {
  job_id: string;
  kind: string;
  status: string;
  created_at: string;
};

/** Assistant thread (`thr_threads` type ASSISTANT). */
export type ChatConversationRow = {
  id: string;
  title: string | null;
  createdAt: string;
  updatedAt: string;
  archivedAt?: string | null;
};

export type ChatMessageRole = "user" | "assistant" | "tool_result";

/** Persisted assistant message (`thr_messages`). */
export type ChatMessageRow = {
  id: string;
  position: number;
  role: ChatMessageRole;
  accountId?: string | null;
  content: unknown;
  createdAt: string;
  interrupted: boolean;
};
