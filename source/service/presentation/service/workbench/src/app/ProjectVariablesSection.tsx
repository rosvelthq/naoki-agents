import { useCallback, useEffect, useState } from "react";

import { GuidedSection } from "@/components/workbench/GuidedSection";
import { WbSelect } from "@/components/workbench/FormField";
import { RefreshButton } from "@/components/workbench/RefreshButton";
import {
  VariablesEditor,
  type VariableEntry,
  type VariableFormState,
} from "@/components/workbench/VariablesEditor";
import { apiErrorMessage, apiFetch } from "@/lib/api";
import type { RepoLinkRow } from "@/app/types";

type Props = {
  projectId: string;
  repoLinks: RepoLinkRow[];
  useProxy: boolean;
  apiBaseUrl: string;
  bearerToken: string;
  organizationId: string;
};

export function ProjectVariablesSection({
  projectId,
  repoLinks,
  useProxy,
  apiBaseUrl,
  bearerToken,
  organizationId,
}: Props) {
  const env = { useProxy, apiBaseUrl, bearerToken, organizationId };
  const [repoKey, setRepoKey] = useState("");
  const [rows, setRows] = useState<VariableEntry[]>([]);
  const [missing, setMissing] = useState<string[]>([]);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    if (!repoKey && repoLinks.length > 0 && repoLinks[0].repository_id) {
      setRepoKey(repoLinks[0].repository_id);
    }
  }, [repoLinks, repoKey]);

  const load = useCallback(async () => {
    if (!projectId || !repoKey) {
      setRows([]);
      return;
    }
    setBusy(true);
    setError(null);
    try {
      const [varsRes, declRes] = await Promise.all([
        apiFetch({
          ...env,
          method: "GET",
          path: `/v1/projects/${encodeURIComponent(projectId)}/repositories/${encodeURIComponent(repoKey)}/variables`,
          withOrgHeader: true,
        }),
        apiFetch({
          ...env,
          method: "GET",
          path: `/v1/projects/${encodeURIComponent(projectId)}/declared_requirements`,
          withOrgHeader: true,
        }),
      ]);
      if (!varsRes.ok) throw new Error(apiErrorMessage(varsRes));
      const varsJson = varsRes.json as { variables?: VariableEntry[] } | undefined;
      const next = Array.isArray(varsJson?.variables) ? varsJson.variables : [];
      setRows(next);
      if (declRes.ok) {
        const d = declRes.json as {
          envs?: Array<{ name?: string; declared_by?: string[] }>;
        } | undefined;
        const localNames = new Set(next.map((v) => v.name));
        setMissing(
          (Array.isArray(d?.envs) ? d.envs : [])
            .filter(
              (e) =>
                typeof e.name === "string" &&
                Array.isArray(e.declared_by) &&
                e.declared_by.includes(repoKey) &&
                !localNames.has(e.name),
            )
            .map((e) => e.name as string),
        );
      } else {
        setMissing([]);
      }
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
      setRows([]);
    } finally {
      setBusy(false);
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [projectId, repoKey, useProxy, apiBaseUrl, bearerToken, organizationId]);

  useEffect(() => {
    void load();
  }, [load]);

  async function save(form: VariableFormState) {
    if (!repoKey || !form.name.trim() || form.valueTargets.length === 0) {
      const msg = "name and at least one environment are required";
      setError(msg);
      throw new Error(msg);
    }
    const name = form.name.trim();
    const keep = new Set(form.valueTargets);
    const existingTargets = new Set(
      rows.filter((r) => r.name === name).map((r) => r.value_target),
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
        for (const valueTarget of form.valueTargets) {
          const res = await apiFetch({
            ...env,
            method: "PUT",
            path: `/v1/projects/${encodeURIComponent(projectId)}/repositories/${encodeURIComponent(repoKey)}/variables/${encodeURIComponent(name)}`,
            withOrgHeader: true,
            body: {
              value: form.value,
              sensitive: form.sensitive,
              value_target: valueTarget,
            },
          });
          if (!res.ok) throw new Error(apiErrorMessage(res));
        }
      }
      // Drop targets unchecked in the edit dialog (upsert alone cannot remove them).
      for (const row of rows) {
        if (row.name !== name || keep.has(row.value_target)) continue;
        const qs = new URLSearchParams({ value_target: row.value_target });
        const res = await apiFetch({
          ...env,
          method: "DELETE",
          path: `/v1/projects/${encodeURIComponent(projectId)}/repositories/${encodeURIComponent(repoKey)}/variables/${encodeURIComponent(name)}?${qs}`,
          withOrgHeader: true,
        });
        if (!res.ok) throw new Error(apiErrorMessage(res));
      }
      await load();
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
      throw e;
    } finally {
      setBusy(false);
    }
  }

  async function removeEntries(entries: VariableEntry[]) {
    if (!repoKey || entries.length === 0) return;
    setBusy(true);
    setError(null);
    try {
      for (const row of entries) {
        const qs = new URLSearchParams({ value_target: row.value_target });
        const res = await apiFetch({
          ...env,
          method: "DELETE",
          path: `/v1/projects/${encodeURIComponent(projectId)}/repositories/${encodeURIComponent(repoKey)}/variables/${encodeURIComponent(row.name)}?${qs}`,
          withOrgHeader: true,
        });
        if (!res.ok) throw new Error(apiErrorMessage(res));
      }
      await load();
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
      throw e;
    } finally {
      setBusy(false);
    }
  }

  return (
    <GuidedSection
      title="Environment Variables"
      divided
      actions={<RefreshButton loading={busy} onClick={() => void load()} />}
    >
      <p className="mb-4 text-sm text-ink-secondary">
        Environment Variables for a linked repository — independent values per Development,
        Preview, and Production.
      </p>
      {repoLinks.length === 0 ? (
        <p className="text-sm text-ink-secondary">Link a repository first.</p>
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
              {repoLinks.map((l) => (
                <option key={l.id} value={l.repository_id || ""}>
                  {l.repo_full_name}
                  {!l.repository_id ? " (missing repository_id)" : ""}
                </option>
              ))}
            </WbSelect>
          </div>

          <VariablesEditor
            rows={rows}
            busy={busy || !repoKey}
            error={error}
            emptyLabel="No environment variables for this repository."
            suggestions={missing}
            onSave={(form) => save(form)}
            onDeleteEntries={(entries) => removeEntries(entries)}
          />
        </>
      )}
    </GuidedSection>
  );
}
