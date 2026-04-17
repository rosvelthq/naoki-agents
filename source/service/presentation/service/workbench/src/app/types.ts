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
  priority: number;
};

export type TicketDetail = {
  id: string;
  name: string;
  description: string;
  status: string;
  priority: number;
  /** ISO timestamps from the API (optional for older mocks). */
  createdAt?: string;
  updatedAt?: string;
  confidence?: number;
  complexity?: string;
  dueDate?: string;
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

export type RepoRow = { id: string; localPath: string; remote: string; baseBranch: string };
export type DirectiveRow = { id?: string; kind: string; name: string; content: string };

export type GetProjectPayload = {
  id: string;
  name: string;
  repositories: RepoRow[];
  directives: DirectiveRow[];
};
