import { useCallback, useEffect, useState } from "react";
import { Link, useParams } from "react-router-dom";

import { GuidedBreadcrumb } from "@/components/workbench/GuidedBreadcrumb";
import { GuidedPageIntro } from "@/components/workbench/GuidedPageIntro";
import { GuidedSection } from "@/components/workbench/GuidedSection";
import { RefreshButton } from "@/components/workbench/RefreshButton";
import { WbButton } from "@/components/workbench/WbButton";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table";
import { apiErrorMessage, apiFetch } from "@/lib/api";
import { useWorkbenchStore } from "@/store/workbenchStore";

type BindingRow = {
  actionKind: string;
  title: string;
  description: string;
  trigger: string;
  enabled: boolean;
  defaultEnabled: boolean;
  bound: boolean;
};

type RunRow = {
  id: string;
  ticketId: string;
  actionKind: string;
  occurrenceKey: string;
  status: string;
  currentStep: string;
  errorMessage: string;
  createdAt: string;
};

export function AppProjectAutomationsPage() {
  const { projectId = "" } = useParams();
  const useProxy = useWorkbenchStore((s) => s.useProxy);
  const apiBaseUrl = useWorkbenchStore((s) => s.apiBaseUrl);
  const bearerToken = useWorkbenchStore((s) => s.bearerToken);
  const organizationId = useWorkbenchStore((s) => s.organizationId);

  const [bindings, setBindings] = useState<BindingRow[]>([]);
  const [runs, setRuns] = useState<RunRow[]>([]);
  const [runsTotal, setRunsTotal] = useState(0);
  const [error, setError] = useState<string | null>(null);
  const [loading, setLoading] = useState(true);
  const [busyKind, setBusyKind] = useState<string | null>(null);

  const canLoad = Boolean(bearerToken.trim() && organizationId.trim() && projectId.trim());

  const load = useCallback(async () => {
    if (!canLoad) {
      setLoading(false);
      setError("Set bearer token and organization in Settings.");
      return;
    }
    setLoading(true);
    setError(null);
    const env = { useProxy, apiBaseUrl, bearerToken, organizationId };
    try {
      const [bRes, rRes] = await Promise.all([
        apiFetch({
          ...env,
          method: "GET",
          path: `/v1/projects/${encodeURIComponent(projectId)}/action-bindings`,
          withOrgHeader: true,
        }),
        apiFetch({
          ...env,
          method: "GET",
          path: `/v1/projects/${encodeURIComponent(projectId)}/action-runs?limit=25&offset=0`,
          withOrgHeader: true,
        }),
      ]);
      if (!bRes.ok) {
        setError(apiErrorMessage(bRes));
        setBindings([]);
        setRuns([]);
        return;
      }
      if (!rRes.ok) {
        setError(apiErrorMessage(rRes));
        setBindings([]);
        setRuns([]);
        return;
      }
      const bJson = bRes.json as { items?: BindingRow[] } | undefined;
      const rJson = rRes.json as { items?: RunRow[]; total?: number } | undefined;
      setBindings(Array.isArray(bJson?.items) ? bJson.items : []);
      setRuns(Array.isArray(rJson?.items) ? rJson.items : []);
      setRunsTotal(typeof rJson?.total === "number" ? rJson.total : 0);
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
      setBindings([]);
      setRuns([]);
    } finally {
      setLoading(false);
    }
  }, [apiBaseUrl, bearerToken, canLoad, organizationId, projectId, useProxy]);

  useEffect(() => {
    void load();
  }, [load]);

  const setEnabled = async (kind: string, enabled: boolean) => {
    if (!canLoad) return;
    setBusyKind(kind);
    setError(null);
    const res = await apiFetch({
      useProxy,
      apiBaseUrl,
      bearerToken,
      organizationId,
      method: "PUT",
      path: `/v1/projects/${encodeURIComponent(projectId)}/action-bindings/${encodeURIComponent(kind)}`,
      withOrgHeader: true,
      body: { enabled },
    });
    if (!res.ok) {
      setError(apiErrorMessage(res));
      setBusyKind(null);
      return;
    }
    setBusyKind(null);
    await load();
  };

  return (
    <div className="space-y-8">
      <GuidedBreadcrumb
        items={[
          { label: "Projects", to: "/app/projects" },
          { label: "Project", to: `/app/projects/${encodeURIComponent(projectId)}` },
          { label: "Automations" },
        ]}
      />
      <GuidedPageIntro
        title="Automations"
        description="Enable platform Actions for this project. Runs appear below after accept/publish merge."
      />

      {!canLoad ? (
        <p className="text-sm text-ink-muted">Configure bearer + organization in Settings first.</p>
      ) : null}
      {error ? <p className="text-sm text-red-700">{error}</p> : null}

      <GuidedSection
        title="Actions"
        divided
        actions={<RefreshButton onClick={() => void load()} disabled={loading} />}
      >
        {loading ? (
          <p className="text-sm text-ink-muted">Loading…</p>
        ) : bindings.length === 0 ? (
          <p className="text-sm text-ink-muted">No Actions in catalog yet.</p>
        ) : (
          <ul className="divide-y divide-border/60">
            {bindings.map((b) => (
              <li
                key={b.actionKind}
                className="flex flex-col gap-3 py-4 sm:flex-row sm:items-start sm:justify-between"
              >
                <div className="min-w-0 space-y-1">
                  <div className="text-sm font-semibold tracking-tight">{b.title}</div>
                  <p className="text-sm text-ink-secondary">{b.description}</p>
                  <p className="text-xs text-ink-muted">
                    Kind <code className="font-mono">{b.actionKind}</code>
                    {" · "}
                    Trigger <code className="font-mono">{b.trigger}</code>
                    {!b.bound ? " · using default" : null}
                  </p>
                </div>
                <div className="flex shrink-0 items-center gap-2">
                  <span className={`text-xs font-medium ${b.enabled ? "text-mint-900" : "text-ink-muted"}`}>
                    {b.enabled ? "On" : "Off"}
                  </span>
                  <WbButton
                    type="button"
                    size="sm"
                    disabled={busyKind === b.actionKind || loading}
                    onClick={() => void setEnabled(b.actionKind, !b.enabled)}
                  >
                    {b.enabled ? "Disable" : "Enable"}
                  </WbButton>
                </div>
              </li>
            ))}
          </ul>
        )}
      </GuidedSection>

      <GuidedSection title="Recent runs" divided>
        {runs.length === 0 ? (
          <p className="text-sm text-ink-muted">No runs yet for this project.</p>
        ) : (
          <>
            <p className="mb-3 text-xs text-ink-muted">{runsTotal} total</p>
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>Status</TableHead>
                  <TableHead>Kind</TableHead>
                  <TableHead>Step</TableHead>
                  <TableHead>Ticket</TableHead>
                  <TableHead>When</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {runs.map((run) => (
                  <TableRow key={run.id}>
                    <TableCell className="font-medium">{run.status}</TableCell>
                    <TableCell className="font-mono text-xs">{run.actionKind}</TableCell>
                    <TableCell className="text-xs">{run.currentStep || "—"}</TableCell>
                    <TableCell className="font-mono text-xs">
                      <Link
                        className="text-primary hover:underline"
                        to={`/app/projects/${encodeURIComponent(projectId)}`}
                      >
                        {run.ticketId.slice(0, 8)}…
                      </Link>
                    </TableCell>
                    <TableCell className="text-xs text-ink-muted">
                      {run.createdAt ? new Date(run.createdAt).toLocaleString() : "—"}
                    </TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          </>
        )}
      </GuidedSection>
    </div>
  );
}
