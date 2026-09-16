import { useCallback, useEffect, useMemo, useState } from "react";
import { Link } from "react-router-dom";
import { Zap } from "lucide-react";

import { apiErrorMessage, apiFetch } from "@/lib/api";
import { GuidedPageIntro } from "@/components/workbench/GuidedPageIntro";
import { GuidedSection } from "@/components/workbench/GuidedSection";
import { RefreshButton } from "@/components/workbench/RefreshButton";
import { WbButton } from "@/components/workbench/WbButton";
import { WbInput, WbSelect } from "@/components/workbench/FormField";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table";
import { useWorkbenchStore } from "@/store/workbenchStore";

const PROBE_PROJECT_ID = "01a0ac59-2b6b-7dbf-912c-01c836bd144d";

type ProjectRow = {
  id: string;
  name: string;
};

type ActionRunDTO = {
  id: string;
  projectId: string;
  ticketId: string;
  actionKind: string;
  occurrenceKey: string;
  status: string;
  currentStep: string;
  jobId: string;
  errorCode: string;
  errorMessage: string;
  createdAt: string;
  updatedAt: string;
};

type ApiEnv = {
  useProxy: boolean;
  apiBaseUrl: string;
  bearerToken: string;
  organizationId: string;
};

function formatTs(value: string) {
  if (!value) return "—";
  const d = new Date(value);
  if (Number.isNaN(d.getTime())) return value;
  return d.toLocaleString();
}

function statusClass(status: string) {
  switch (status) {
    case "succeeded":
      return "text-mint-900";
    case "failed":
      return "text-red-800";
    case "running":
      return "text-amber-900";
    default:
      return "text-ink-secondary";
  }
}

export function ActionsPage() {
  const useProxy = useWorkbenchStore((s) => s.useProxy);
  const apiBaseUrl = useWorkbenchStore((s) => s.apiBaseUrl);
  const bearerToken = useWorkbenchStore((s) => s.bearerToken);
  const organizationId = useWorkbenchStore((s) => s.organizationId);
  const env: ApiEnv = useMemo(
    () => ({ useProxy, apiBaseUrl, bearerToken, organizationId }),
    [useProxy, apiBaseUrl, bearerToken, organizationId],
  );

  const [projects, setProjects] = useState<ProjectRow[]>([]);
  const [projectId, setProjectId] = useState(PROBE_PROJECT_ID);
  const [runs, setRuns] = useState<ActionRunDTO[]>([]);
  const [total, setTotal] = useState(0);
  const [statusFilter, setStatusFilter] = useState("");
  const [kindFilter, setKindFilter] = useState("");
  const [busy, setBusy] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [loadedOnce, setLoadedOnce] = useState(false);

  const envReady = !!env.bearerToken && !!env.organizationId;

  const filteredRuns = useMemo(() => {
    return runs.filter((run) => {
      if (statusFilter && run.status !== statusFilter) return false;
      if (kindFilter && run.actionKind !== kindFilter) return false;
      return true;
    });
  }, [runs, statusFilter, kindFilter]);

  const loadProjects = useCallback(async () => {
    if (!envReady) return;
    setBusy("projects");
    try {
      const res = await apiFetch({
        ...env,
        method: "GET",
        path: "/v1/projects?limit=100",
        withOrgHeader: true,
      });
      if (!res.ok) {
        setError(apiErrorMessage(res));
        setProjects([]);
        return;
      }
      const r = res.json as { items?: { id?: string; name?: string }[] } | undefined;
      const rows = (r?.items ?? [])
        .filter((p) => typeof p.id === "string" && typeof p.name === "string")
        .map((p) => ({ id: p.id as string, name: p.name as string }));
      setProjects(rows);
      if (!projectId && rows.length > 0) {
        setProjectId(rows[0].id);
      }
    } finally {
      setBusy(null);
    }
  }, [env, envReady, projectId]);

  const loadRuns = useCallback(async () => {
    if (!envReady || !projectId.trim()) {
      setRuns([]);
      setTotal(0);
      return;
    }
    setError(null);
    setBusy("runs");
    try {
      const res = await apiFetch({
        ...env,
        method: "GET",
        path: `/v1/projects/${encodeURIComponent(projectId.trim())}/action-runs?limit=100`,
        withOrgHeader: true,
      });
      if (!res.ok) {
        setError(apiErrorMessage(res));
        setRuns([]);
        setTotal(0);
        return;
      }
      const r = res.json as { items?: ActionRunDTO[]; total?: number } | undefined;
      setRuns(r?.items ?? []);
      setTotal(r?.total ?? 0);
      setLoadedOnce(true);
    } finally {
      setBusy(null);
    }
  }, [env, envReady, projectId]);

  useEffect(() => {
    if (!envReady) return;
    void loadProjects();
  }, [envReady, loadProjects]);

  useEffect(() => {
    if (!envReady || !projectId.trim()) return;
    void loadRuns();
  }, [envReady, projectId, loadRuns]);

  return (
    <div className="wb-stack">
      <GuidedPageIntro
        title="Actions"
        description="Run history only. To enable/disable Actions, open the project → Automations."
        actions={
          <RefreshButton
            loading={busy === "runs"}
            disabled={!envReady || !projectId.trim()}
            label="Refresh"
            onClick={() => void loadRuns()}
          />
        }
      />

      {!envReady ? (
        <p className="text-sm text-amber-900">
          Set bearer token and organization id in Settings first.
        </p>
      ) : null}
      {error ? <p className="text-sm text-red-800">{error}</p> : null}

      <GuidedSection
        title="Project"
        description="Action runs are scoped to a Naoki project."
        divided
      >
        <div className="flex flex-wrap items-end gap-3">
          <label className="min-w-[14rem] flex-1 space-y-1">
            <span className="text-xs text-ink-muted">Project</span>
            <WbSelect
              className="text-sm"
              value={projects.some((p) => p.id === projectId) ? projectId : ""}
              onChange={(e) => {
                if (e.target.value) setProjectId(e.target.value);
              }}
              disabled={!envReady || busy === "projects"}
            >
              <option value="">Select project…</option>
              {projects.map((p) => (
                <option key={p.id} value={p.id}>
                  {p.name}
                </option>
              ))}
            </WbSelect>
          </label>
          <label className="min-w-[18rem] flex-[2] space-y-1">
            <span className="text-xs text-ink-muted">Project ID</span>
            <WbInput
              className="font-mono text-sm"
              value={projectId}
              onChange={(e) => setProjectId(e.target.value)}
              placeholder={PROBE_PROJECT_ID}
              disabled={!envReady}
            />
          </label>
          <WbButton
            type="button"
            variant="primary"
            disabled={!envReady || !projectId.trim() || busy === "runs"}
            onClick={() => void loadRuns()}
          >
            {busy === "runs" ? "Loading…" : "Load runs"}
          </WbButton>
        </div>
      </GuidedSection>

      <GuidedSection
        title="Action runs"
        description={
          loadedOnce
            ? `${filteredRuns.length} shown${total ? ` · ${total} total` : ""}`
            : "Fetch runs for the selected project."
        }
        divided
        actions={
          <div className="flex flex-wrap items-center gap-2">
            <WbSelect
              aria-label="Filter by status"
              value={statusFilter}
              onChange={(e) => setStatusFilter(e.target.value)}
              className="w-auto min-w-[8rem]"
            >
              <option value="">All statuses</option>
              <option value="pending">pending</option>
              <option value="running">running</option>
              <option value="succeeded">succeeded</option>
              <option value="failed">failed</option>
            </WbSelect>
            <WbSelect
              aria-label="Filter by kind"
              value={kindFilter}
              onChange={(e) => setKindFilter(e.target.value)}
              className="w-auto min-w-[10rem]"
            >
              <option value="">All kinds</option>
              <option value="supabase_on_merge">supabase_on_merge</option>
              <option value="supabase_on_publish">supabase_on_publish</option>
            </WbSelect>
          </div>
        }
      >
        {busy === "runs" && !loadedOnce ? (
          <p className="text-sm text-ink-muted">Loading action runs…</p>
        ) : null}
        {loadedOnce && filteredRuns.length === 0 ? (
          <p className="flex items-center gap-2 text-sm text-ink-muted">
            <Zap className="size-4 shrink-0" aria-hidden />
            No action runs for this project
            {statusFilter || kindFilter ? " matching filters" : ""}.
          </p>
        ) : null}
        {filteredRuns.length > 0 ? (
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>Status</TableHead>
                <TableHead>Kind</TableHead>
                <TableHead>Step</TableHead>
                <TableHead>Ticket</TableHead>
                <TableHead>Occurrence</TableHead>
                <TableHead>Error</TableHead>
                <TableHead>Created</TableHead>
                <TableHead>Updated</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {filteredRuns.map((run) => (
                <TableRow key={run.id}>
                  <TableCell>
                    <span className={`font-medium ${statusClass(run.status)}`}>
                      {run.status}
                    </span>
                  </TableCell>
                  <TableCell>
                    <code className="text-xs">{run.actionKind}</code>
                  </TableCell>
                  <TableCell className="text-ink-secondary">
                    {run.currentStep || "—"}
                  </TableCell>
                  <TableCell>
                    {run.ticketId ? (
                      <Link
                        className="font-mono text-xs text-primary underline-offset-2 hover:underline"
                        to={`/app/projects/${encodeURIComponent(run.projectId)}`}
                        title="Open project (ticket detail needs tracker id)"
                      >
                        {run.ticketId}
                      </Link>
                    ) : (
                      "—"
                    )}
                  </TableCell>
                  <TableCell>
                    <code className="max-w-[10rem] truncate text-xs text-ink-muted block">
                      {run.occurrenceKey || "—"}
                    </code>
                  </TableCell>
                  <TableCell className="max-w-[14rem]">
                    {run.errorCode || run.errorMessage ? (
                      <span
                        className="block truncate text-xs text-red-800"
                        title={[run.errorCode, run.errorMessage]
                          .filter(Boolean)
                          .join(": ")}
                      >
                        {run.errorCode
                          ? `${run.errorCode}${run.errorMessage ? `: ${run.errorMessage}` : ""}`
                          : run.errorMessage}
                      </span>
                    ) : (
                      <span className="text-ink-muted">—</span>
                    )}
                  </TableCell>
                  <TableCell className="text-xs text-ink-muted whitespace-nowrap">
                    {formatTs(run.createdAt)}
                  </TableCell>
                  <TableCell className="text-xs text-ink-muted whitespace-nowrap">
                    {formatTs(run.updatedAt)}
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        ) : null}
      </GuidedSection>
    </div>
  );
}
