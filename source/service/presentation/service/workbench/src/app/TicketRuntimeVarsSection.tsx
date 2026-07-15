import { useCallback, useEffect, useMemo, useState } from "react";

import { GuidedSection } from "@/components/workbench/GuidedSection";
import { WbSelect } from "@/components/workbench/FormField";
import { RefreshButton } from "@/components/workbench/RefreshButton";
import { TicketRuntimePrefs } from "@/components/workbench/variables/TicketRuntimePrefs";
import {
  VariablesEditor,
  type VariableEntry,
  type VariableFormState,
  type VariableRepoOption,
} from "@/components/workbench/VariablesEditor";
import { apiErrorMessage, apiFetch } from "@/lib/api";

type Props = {
  ticketId: string;
  projectId: string;
  initialValueTarget?: string;
  initialRunMode?: string;
  useProxy: boolean;
  apiBaseUrl: string;
  bearerToken: string;
  organizationId: string;
};

export function TicketRuntimeVarsSection({
  ticketId,
  projectId,
  initialValueTarget = "development",
  initialRunMode = "run",
  useProxy,
  apiBaseUrl,
  bearerToken,
  organizationId,
}: Props) {
  const env = { useProxy, apiBaseUrl, bearerToken, organizationId };
  const [valueTarget, setValueTarget] = useState(initialValueTarget || "development");
  const [runMode, setRunMode] = useState(initialRunMode || "run");
  const [overlays, setOverlays] = useState<VariableEntry[]>([]);
  const [repos, setRepos] = useState<VariableRepoOption[]>([]);
  const [repoKey, setRepoKey] = useState("");
  const [suggested, setSuggested] = useState<string[]>([]);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    if (initialValueTarget) setValueTarget(initialValueTarget);
    if (initialRunMode) setRunMode(initialRunMode);
  }, [initialValueTarget, initialRunMode]);

  useEffect(() => {
    if (!projectId) {
      setRepos([]);
      return;
    }
    void (async () => {
      const res = await apiFetch({
        ...env,
        method: "GET",
        path: `/v1/projects/${encodeURIComponent(projectId)}/repository-links`,
        withOrgHeader: true,
      });
      if (!res.ok) {
        setRepos([]);
        return;
      }
      const o = res.json as { links?: Array<{ repository_id?: string; repo_full_name?: string }> } | undefined;
      const next = (o?.links ?? [])
        .filter((l) => typeof l.repository_id === "string" && l.repository_id.length > 0)
        .map((l) => ({
          repository_id: l.repository_id as string,
          label: typeof l.repo_full_name === "string" ? l.repo_full_name : l.repository_id!,
        }));
      setRepos(next);
      setRepoKey((prev) => prev || next[0]?.repository_id || "");
    })();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [projectId, useProxy, apiBaseUrl, bearerToken, organizationId]);

  const loadOverlays = useCallback(async () => {
    setBusy(true);
    setError(null);
    try {
      const res = await apiFetch({
        ...env,
        method: "GET",
        path: `/v1/tickets/${encodeURIComponent(ticketId)}/variable-overlays`,
        withOrgHeader: true,
      });
      if (!res.ok) throw new Error(apiErrorMessage(res));
      const json = res.json as {
        overlays?: Array<{
          repository_id: string;
          name: string;
          value_target: string;
          value?: string;
          sensitive: boolean;
          reference?: string;
        }>;
      } | undefined;
      setOverlays(
        (Array.isArray(json?.overlays) ? json.overlays : []).map((o) => ({
          repository_id: o.repository_id,
          name: o.name,
          value_target: o.value_target,
          value: o.value,
          sensitive: o.sensitive,
          reference: o.reference,
        })),
      );
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
      setOverlays([]);
    } finally {
      setBusy(false);
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [ticketId, useProxy, apiBaseUrl, bearerToken, organizationId]);

  const rowsForRepo = useMemo(
    () => (repoKey ? overlays.filter((o) => o.repository_id === repoKey) : overlays),
    [overlays, repoKey],
  );

  const loadSuggestions = useCallback(async () => {
    if (!projectId || !repoKey) {
      setSuggested([]);
      return;
    }
    const res = await apiFetch({
      ...env,
      method: "GET",
      path: `/v1/projects/${encodeURIComponent(projectId)}/declared_requirements?ticket_id=${encodeURIComponent(ticketId)}`,
      withOrgHeader: true,
    });
    if (!res.ok) {
      setSuggested([]);
      return;
    }
    const d = res.json as {
      envs?: Array<{ name?: string; declared_by?: string[] }>;
    } | undefined;
    const overlayNames = new Set(rowsForRepo.map((o) => o.name));
    setSuggested(
      (Array.isArray(d?.envs) ? d.envs : [])
        .filter(
          (e) =>
            typeof e.name === "string" &&
            Array.isArray(e.declared_by) &&
            e.declared_by.includes(repoKey) &&
            !overlayNames.has(e.name),
        )
        .map((e) => e.name as string),
    );
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [projectId, repoKey, ticketId, rowsForRepo, useProxy, apiBaseUrl, bearerToken, organizationId]);

  useEffect(() => {
    void loadOverlays();
  }, [loadOverlays]);

  useEffect(() => {
    void loadSuggestions();
  }, [loadSuggestions]);

  async function patchRuntime(partial: { value_target?: string; run_mode?: string }) {
    setBusy(true);
    setError(null);
    try {
      const res = await apiFetch({
        ...env,
        method: "PATCH",
        path: `/v1/tickets/${encodeURIComponent(ticketId)}/runtime-vars`,
        withOrgHeader: true,
        body: partial,
      });
      if (!res.ok) throw new Error(apiErrorMessage(res));
      const json = res.json as { value_target?: string; run_mode?: string } | undefined;
      if (typeof json?.value_target === "string") setValueTarget(json.value_target);
      if (typeof json?.run_mode === "string") setRunMode(json.run_mode);
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
      throw e;
    } finally {
      setBusy(false);
    }
  }

  async function save(form: VariableFormState) {
    const repositoryId = repoKey || form.repositoryId;
    if (!repositoryId?.trim() || !form.name.trim() || form.valueTargets.length === 0) {
      const msg = "repository, name, and at least one environment are required";
      setError(msg);
      throw new Error(msg);
    }
    const name = form.name.trim();
    const keep = new Set(form.valueTargets);
    const existingTargets = new Set(
      rowsForRepo.filter((r) => r.name === name).map((r) => r.value_target),
    );
    if (!form.value) {
      const added = form.valueTargets.filter((t) => !existingTargets.has(t));
      if (added.length > 0) {
        const msg = "value is required when adding new environments";
        setError(msg);
        throw new Error(msg);
      }
    }
    setBusy(true);
    setError(null);
    try {
      if (form.value) {
        for (const vt of form.valueTargets) {
          const res = await apiFetch({
            ...env,
            method: "PUT",
            path: `/v1/tickets/${encodeURIComponent(ticketId)}/variable-overlays/${encodeURIComponent(repositoryId.trim())}/${encodeURIComponent(name)}`,
            withOrgHeader: true,
            body: { value: form.value, sensitive: form.sensitive, value_target: vt },
          });
          if (!res.ok) throw new Error(apiErrorMessage(res));
        }
      }
      // Drop targets unchecked in the edit dialog (upsert alone cannot remove them).
      for (const row of rowsForRepo) {
        if (row.name !== name || keep.has(row.value_target)) continue;
        const qs = new URLSearchParams({ value_target: row.value_target });
        const res = await apiFetch({
          ...env,
          method: "DELETE",
          path: `/v1/tickets/${encodeURIComponent(ticketId)}/variable-overlays/${encodeURIComponent(repositoryId.trim())}/${encodeURIComponent(name)}?${qs}`,
          withOrgHeader: true,
        });
        if (!res.ok) throw new Error(apiErrorMessage(res));
      }
      await loadOverlays();
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
      throw e;
    } finally {
      setBusy(false);
    }
  }

  async function removeEntries(entries: VariableEntry[]) {
    setBusy(true);
    setError(null);
    try {
      for (const row of entries) {
        if (!row.repository_id) continue;
        const qs = new URLSearchParams({ value_target: row.value_target });
        const res = await apiFetch({
          ...env,
          method: "DELETE",
          path: `/v1/tickets/${encodeURIComponent(ticketId)}/variable-overlays/${encodeURIComponent(row.repository_id)}/${encodeURIComponent(row.name)}?${qs}`,
          withOrgHeader: true,
        });
        if (!res.ok) throw new Error(apiErrorMessage(res));
      }
      await loadOverlays();
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
      throw e;
    } finally {
      setBusy(false);
    }
  }

  return (
    <GuidedSection
      title="Runtime vars & overlays"
      divided
      actions={<RefreshButton loading={busy} onClick={() => void loadOverlays()} />}
    >
      <p className="mb-3 text-sm text-ink-secondary">
        Boot prefs for this ticket, plus overlay variables that override the project store.
      </p>

      <TicketRuntimePrefs
        valueTarget={valueTarget}
        runMode={runMode}
        busy={busy}
        onValueTargetChange={(v) => {
          const prev = valueTarget;
          setValueTarget(v);
          void patchRuntime({ value_target: v }).catch(() => setValueTarget(prev));
        }}
        onRunModeChange={(v) => {
          const prev = runMode;
          setRunMode(v);
          void patchRuntime({ run_mode: v }).catch(() => setRunMode(prev));
        }}
      />

      {repos.length === 0 ? (
        <p className="text-sm text-ink-secondary">Link a repository on the project first.</p>
      ) : (
        <>
          <div className="mb-3 flex flex-wrap items-center gap-2">
            <span className="text-xs text-ink-muted">Repository</span>
            <WbSelect
              value={repoKey}
              onChange={(e) => setRepoKey(e.target.value)}
              disabled={busy}
              className="w-auto min-w-[16rem] max-w-full"
            >
              {repos.map((r) => (
                <option key={r.repository_id} value={r.repository_id}>
                  {r.label}
                </option>
              ))}
            </WbSelect>
          </div>

          <VariablesEditor
            rows={rowsForRepo}
            busy={busy || !repoKey}
            error={error}
            emptyLabel="No ticket overlays for this repository."
            suggestions={suggested}
            onSave={(form) => save(form)}
            onDeleteEntries={(entries) => removeEntries(entries)}
          />
        </>
      )}
    </GuidedSection>
  );
}
