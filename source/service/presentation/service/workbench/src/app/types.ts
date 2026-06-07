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
};

/** Ticket thread (e.g. DISCUSSION, WORKLOG). */
export type TicketThread = {
  id: string;
  type: string;
};

/** Message in a ticket thread. */
export type TicketMessage = {
  id: string;
  author: string;
  message: string;
  createdAt: string;
};

/** Ticket relation edge (from → to with a type). */
export type TicketRelation = {
  id: string;
  fromTicketId: string;
  toTicketId: string;
  type: string;
};

export type DirectiveRow = { id?: string; kind: string; name: string; content: string };

export type GetProjectPayload = {
  id: string;
  name: string;
  directives: DirectiveRow[];
};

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
  repo_id: number;
  repo_full_name: string;
  created_by_user_id: string;
  created_at: string;
};
