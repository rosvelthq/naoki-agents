import { apiFetch, type ApiFetchInput, type ApiFetchResult } from "@/lib/api";

export type NaokifileApiEnv = Pick<
  ApiFetchInput,
  "useProxy" | "apiBaseUrl" | "bearerToken" | "organizationId"
>;

export type NaokifileDiagnostic = {
  code: string;
  severity: string;
  path: string;
  message: string;
  line?: number;
  column?: number;
};

export type NaokifileSnapshot = {
  project_id: string;
  repository_id: string;
  repository?: {
    full_name?: string;
    provider?: string;
    branch?: string;
    head_commit_sha?: string;
  };
  /** Committed NAOKIFILE, present whenever the repository has one — the Diff baseline. */
  base?: {
    authored_content?: string;
    branch?: string;
    base_commit_sha?: string;
    document_hash?: string;
  };
  effective?: {
    source_kind?: string;
    revision_id?: string;
    authored_content?: string;
    normalized_content?: string;
    base_commit_sha?: string;
  };
  head?: { revision_id?: string; version?: number };
  readiness?: {
    overall?: string;
    required_action?: string;
    updated_at?: string;
  };
  capabilities?: {
    can_write?: boolean;
    can_evaluate?: boolean;
    can_chat?: boolean;
    can_promote?: boolean;
    /** What the document declares it supports. */
    operations?: string[];
    /** The subset the pipeline can actually execute — gate buttons on this. */
    runnable_operations?: string[];
    /** WORKFLOWS.SCRIPTS names, for the run picker. */
    scripts?: string[];
  };
  /** Why Publish is disabled, straight from the rule promote enforces. */
  promotion_blocked_reason?: string;
};

export type NaokifileValidation = {
  valid: boolean;
  normalized_content?: string | null;
  diagnostics?: NaokifileDiagnostic[];
};

export type NaokifileEvaluation = {
  id: string;
  revision_id?: string;
  operation: string;
  state: string;
  phase?: string;
  sequence?: number;
  diagnostics?: NaokifileDiagnostic[];
  created_at?: string;
  started_at?: string | null;
  finished_at?: string | null;
  error_code?: string;
  error_summary?: string;
  /** Only returned by the single-evaluation endpoint, never by the list. */
  log_tail?: string;
};

function basePath(projectId: string, repositoryId: string): string {
  return `/v1/projects/${encodeURIComponent(projectId)}/repositories/${encodeURIComponent(repositoryId)}/naokifile`;
}

function request(
  env: NaokifileApiEnv,
  method: string,
  path: string,
  body?: unknown,
): Promise<ApiFetchResult> {
  return apiFetch({ ...env, method, path, body, withOrgHeader: true });
}

export function getNaokifileSnapshot(
  env: NaokifileApiEnv,
  projectId: string,
  repositoryId: string,
) {
  return request(env, "GET", basePath(projectId, repositoryId));
}

export function validateNaokifile(
  env: NaokifileApiEnv,
  projectId: string,
  repositoryId: string,
  content: string,
  baseCommitSha?: string,
) {
  return request(env, "POST", `${basePath(projectId, repositoryId)}/validations`, {
    content,
    base_commit_sha: baseCommitSha,
  });
}

export function saveNaokifileDraft(
  env: NaokifileApiEnv,
  projectId: string,
  repositoryId: string,
  input: {
    content: string;
    idempotencyKey: string;
    expectedHeadVersion?: number;
    baseBranch?: string;
    baseCommitSha?: string;
  },
) {
  return request(env, "PUT", `${basePath(projectId, repositoryId)}/draft`, {
    content: input.content,
    idempotency_key: input.idempotencyKey,
    expected_head_version: input.expectedHeadVersion,
    base_branch: input.baseBranch,
    base_commit_sha: input.baseCommitSha,
  });
}

export function discardNaokifileDraft(
  env: NaokifileApiEnv,
  projectId: string,
  repositoryId: string,
  expectedHeadVersion?: number,
) {
  return request(env, "DELETE", `${basePath(projectId, repositoryId)}/draft`, {
    expected_head_version: expectedHeadVersion,
  });
}

export function createNaokifileEvaluation(
  env: NaokifileApiEnv,
  projectId: string,
  repositoryId: string,
  input: {
    revisionId: string;
    idempotencyKey: string;
    operation: "BUILD" | "SMOKE" | "RUN" | "BUILD_SERVE";
    expectedHeadVersion?: number;
  },
) {
  return request(env, "POST", `${basePath(projectId, repositoryId)}/evaluations`, {
    revision_id: input.revisionId,
    idempotency_key: input.idempotencyKey,
    operation: input.operation,
    expected_head_version: input.expectedHeadVersion,
  });
}

export function getNaokifileEvaluation(
  env: NaokifileApiEnv,
  projectId: string,
  repositoryId: string,
  evaluationId: string,
) {
  return request(env, "GET", `${basePath(projectId, repositoryId)}/evaluations/${encodeURIComponent(evaluationId)}`);
}

export function listNaokifileEvaluations(
  env: NaokifileApiEnv,
  projectId: string,
  repositoryId: string,
) {
  return request(env, "GET", `${basePath(projectId, repositoryId)}/evaluations`);
}

export function cancelNaokifileEvaluation(
  env: NaokifileApiEnv,
  projectId: string,
  repositoryId: string,
  evaluationId: string,
) {
  return request(
    env,
    "POST",
    `${basePath(projectId, repositoryId)}/evaluations/${encodeURIComponent(evaluationId)}/cancel`,
  );
}

export type NaokifilePromotion = {
  id: string;
  revision_id: string;
  state: string;
  head_branch?: string;
  commit_sha?: string;
  pull_request_url?: string;
  pull_request_number?: number;
  error_code?: string;
  /** IN_REVIEW ticket wrapping the pull request. */
  review_ticket_id?: string;
  /** Only set by the call that created the ticket — needed to deep-link it. */
  review_tracker_id?: string;
  /** Set when the PR opened but the review ticket could not be filed. */
  review_ticket_error?: string;
};

export function promoteNaokifileRevision(
  env: NaokifileApiEnv,
  projectId: string,
  repositoryId: string,
  revisionId: string,
) {
  return request(
    env,
    "POST",
    `${basePath(projectId, repositoryId)}/revisions/${encodeURIComponent(revisionId)}/pull-requests`,
  );
}

export function listNaokifileThreads(
  env: NaokifileApiEnv,
  projectId: string,
  repositoryId: string,
) {
  return request(env, "GET", `${basePath(projectId, repositoryId)}/threads`);
}

export function createNaokifileThread(
  env: NaokifileApiEnv,
  projectId: string,
  repositoryId: string,
  title?: string,
) {
  return request(env, "POST", `${basePath(projectId, repositoryId)}/threads`, { title });
}

export function listNaokifileThreadMessages(
  env: NaokifileApiEnv,
  projectId: string,
  repositoryId: string,
  threadId: string,
) {
  return request(
    env,
    "GET",
    `${basePath(projectId, repositoryId)}/threads/${encodeURIComponent(threadId)}/messages?limit=100`,
  );
}

export function createNaokifileThreadMessage(
  env: NaokifileApiEnv,
  projectId: string,
  repositoryId: string,
  threadId: string,
  message: string,
) {
  return request(
    env,
    "POST",
    `${basePath(projectId, repositoryId)}/threads/${encodeURIComponent(threadId)}/messages`,
    { message },
  );
}

export function acceptNaokifileProposal(
  env: NaokifileApiEnv,
  projectId: string,
  repositoryId: string,
  revisionId: string,
  expectedHeadVersion?: number,
) {
  return request(
    env,
    "POST",
    `${basePath(projectId, repositoryId)}/proposals/${encodeURIComponent(revisionId)}/accept`,
    { expected_head_version: expectedHeadVersion },
  );
}

export function rejectNaokifileProposal(
  env: NaokifileApiEnv,
  projectId: string,
  repositoryId: string,
  revisionId: string,
  expectedHeadVersion?: number,
) {
  return request(
    env,
    "POST",
    `${basePath(projectId, repositoryId)}/proposals/${encodeURIComponent(revisionId)}/reject`,
    { expected_head_version: expectedHeadVersion },
  );
}
